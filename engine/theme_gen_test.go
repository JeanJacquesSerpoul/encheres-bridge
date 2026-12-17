package engine

// Generator of training deals for the SEF thematic series (see « Compléter les
// séries d'entraînement » in README.md). It is a harness,
// not a test: skipped unless THEME_GEN names a mode, so go test ./... never
// runs it.
//
//	THEME_GEN=freq   measures how often each theme occurs in random deals,
//	                 and prints the share of THEME_GEN_TOTAL each would get;
//	THEME_GEN=write  also appends the new deals to cli/systems/sef/pbn/ and
//	                 updates the "deals" counts of its index.json.
//
// THEME_GEN_TOTAL (5000) is the number of training deals wanted over all the
// themes, those already in the files included: they are kept, never rewritten.
// Each theme gets at least THEME_GEN_MIN (20) new deals; the rest goes by
// frequency, so that a theme's total is proportional to how often it comes up
// at the table. THEME_GEN_DEALS (20000) random deals measure the frequencies,
// THEME_GEN_SEED (2027) makes the whole run reproducible.
//
// A theme is a regular expression on the ids of the rules the engine uses in
// the auction (excl, when set, removes ids from the match), or a function for
// the opener's rebid. The deals are bid by the engine with the current rules,
// and each call carries its rule's meaning and the bidder's hand, in French
// and English, as in the existing series.

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const themeDir = "../cli/systems/sef/pbn"

type theme struct {
	file  string
	incl  string // regexp on a rule id of the auction
	excl  string // ids matching this one do not count
	match func(calls []SeatCall) bool
}

var sefThemes = []theme{
	{file: "4e-couleur-forcing.pbn", incl: `^fcf\.[a-z]+\.ask$`},
	{file: "chasse-croise.pbn", incl: `^1NT\.2C\.2D\.cc3[HS]$`},
	{file: "drury.pbn", incl: `^drury\.[HS]\.(2C|2NT)$`},
	{file: "blackwood-5-cles.pbn", incl: `^bw\.[CDHS]\.`},
	{file: "2-trefle-fort.pbn", incl: `^open\.2C$`},
	{file: "roudi.pbn", incl: `^roudi\.[CDH]\.[HS]$`},
	{file: "rubensohl.pbn", incl: `^rub\.`},
	{file: "2-faible.pbn", incl: `^open\.2[HS]$`},
	{file: "2-carreau-fm.pbn", incl: `^open\.2D$`},
	{file: "splinters.pbn", incl: `splinter`},
	{file: "contre-appel.pbn", incl: `^def\.1[CDHS]\.X(\.fort)?$`},
	{file: "barrages.pbn", incl: `^open\.[34][CDHS]$`},
	{file: "defense-2-faible.pbn", incl: `^d2f\.2[HS]\.[^.]+$`, excl: `\.pass$`},
	{file: "reponses-mineure.pbn", incl: `^1[CD]\.r\.`, excl: `\.pass$`},
	{file: "reponses-majeure.pbn", incl: `^1[HS]\.r\.`, excl: `\.pass$`},
	{file: "texas-majeurs.pbn", incl: `^(1NT\.r\.2[DH](\.55weak)?|2NT\.r\.3[DH])$`},
	{file: "reponses-1sa-2sa.pbn", incl: `^(1NT|2NT)\.r\.`, excl: `\.pass$`},
	{file: "spoutnik.pbn", incl: `^spoutnik\.`},
	{file: "texas-mineurs.pbn", incl: `^1NT\.r\.(2S|3C)(\.minors)?$`},
	{file: "interventions.pbn", incl: `^def\.1[CDHS]\.(1[DHS]|1NT|2[CDHS]|saut\.[HS])(\.ouverture)?$`},
	{file: "michaels.pbn", incl: `^michaels\.`},
	{file: "reveils.pbn", incl: `^rev\.1[CDHS]\.`, excl: `\.pass$`},
	{file: "redemandes-ouvreur.pbn", match: openerRebids},
	{file: "stayman.pbn", incl: `^1NT\.r\.2C(\.54)?$`},
	{file: "landy.pbn", incl: `^(def|rev)1NT\.2C$`},
	{file: "rencontre.pbn", incl: `^renc\.`},
	{file: "controles.pbn", incl: `^(ctl\.|sl\.st\.[HS]\.[CDHS]$)`},
}

// openerRebids: an opening of one in a suit, a response, and the opener's
// second call given by a rule, the opponents passing throughout.
func openerRebids(calls []SeatCall) bool {
	open := -1
	for i, c := range calls {
		if c.Call.Kind != KindPass {
			open = i
			break
		}
	}
	if open < 0 || calls[open].Rule == nil || !regexp.MustCompile(`^open\.1[CDHS]$`).MatchString(calls[open].Rule.ID) {
		return false
	}
	opener := calls[open].Seat
	for i := open + 1; i < len(calls); i++ {
		c := calls[i]
		if sideOf(c.Seat) != sideOf(opener) && c.Call.Kind != KindPass {
			return false
		}
		if c.Seat == (opener+2)%4 && c.Call.Kind == KindPass && i == open+2 {
			return false // the partner passed the opening
		}
		if c.Seat == opener {
			return c.Rule != nil && c.Call.Kind != KindPass
		}
	}
	return false
}

func (th *theme) compile() func([]SeatCall) bool {
	if th.match != nil {
		return th.match
	}
	in := regexp.MustCompile(th.incl)
	var ex *regexp.Regexp
	if th.excl != "" {
		ex = regexp.MustCompile(th.excl)
	}
	return func(calls []SeatCall) bool {
		for _, c := range calls {
			if c.Rule != nil && in.MatchString(c.Rule.ID) && (ex == nil || !ex.MatchString(c.Rule.ID)) {
				return true
			}
		}
		return false
	}
}

// setBoard gives the deal board n's dealer and vulnerability (boardVul).
func setBoard(d *Deal, n int) {
	d.Dealer = (n - 1) % 4
	d.Vul = boardVul[(n-1)%16]
}

type themeIndex struct {
	Files []struct {
		File  string `json:"file"`
		FR    string `json:"fr"`
		EN    string `json:"en"`
		Deals int    `json:"deals"`
	} `json:"files"`
}

func TestThemeDealsGen(t *testing.T) {
	mode := os.Getenv("THEME_GEN")
	if mode == "" {
		t.Skip("THEME_GEN=freq|write")
	}
	data, err := os.ReadFile("../cli/systems/sef/rules.yaml")
	if err != nil {
		t.Fatal(err)
	}
	rs, err := LoadRules(data)
	if err != nil {
		t.Fatal(err)
	}
	SetRules(rs)
	defer SetRules(loadTestRules(t))

	total := int(envInt(t, "THEME_GEN_TOTAL", 5000))
	minAdd := int(envInt(t, "THEME_GEN_MIN", 20))
	sample := int(envInt(t, "THEME_GEN_DEALS", 20000))
	seed := envInt(t, "THEME_GEN_SEED", 2027)

	idxPath := filepath.Join(themeDir, "index.json")
	raw, err := os.ReadFile(idxPath)
	if err != nil {
		t.Fatal(err)
	}
	var idx themeIndex
	if err := json.Unmarshal(raw, &idx); err != nil {
		t.Fatal(err)
	}
	have := map[string]int{}
	for _, f := range idx.Files {
		have[f.File] = f.Deals
	}
	matchers := make([]func([]SeatCall) bool, len(sefThemes))
	for i := range sefThemes {
		if _, ok := have[sefThemes[i].file]; !ok {
			t.Fatalf("%s absent de index.json", sefThemes[i].file)
		}
		matchers[i] = sefThemes[i].compile()
	}

	// Frequencies, on random deals with a random board.
	rng := rand.New(rand.NewSource(seed))
	freq := make([]float64, len(sefThemes))
	for range sample {
		d := randomDeal(rng)
		setBoard(d, rng.Intn(16)+1)
		calls := NewEngine(d).Run()
		for i, m := range matchers {
			if m(calls) {
				freq[i]++
			}
		}
	}
	for i := range freq {
		freq[i] /= float64(sample)
	}

	// Target totals: max(existing + minAdd, k·freq), k such that they sum to total.
	target := func(k float64) (sum int, tg []int) {
		tg = make([]int, len(sefThemes))
		for i, th := range sefThemes {
			tg[i] = max(have[th.file]+minAdd, int(math.Round(k*freq[i])))
			sum += tg[i]
		}
		return sum, tg
	}
	lo, hi := 0.0, float64(total)*1000
	for range 200 {
		mid := (lo + hi) / 2
		if s, _ := target(mid); s > total {
			hi = mid
		} else {
			lo = mid
		}
	}
	sum, tg := target(lo)
	// Rounding: hand the last deals to the most frequent themes.
	order := make([]int, len(sefThemes))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool { return freq[order[a]] > freq[order[b]] })
	for j := 0; sum < total; j++ {
		tg[order[j%len(order)]]++
		sum++
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%-26s %8s %8s %8s %8s\n", "thème", "fréq.", "avant", "ajout", "total")
	for _, i := range order {
		th := sefThemes[i]
		fmt.Fprintf(&b, "%-26s %7.2f%% %8d %8d %8d\n", th.file, 100*freq[i], have[th.file], tg[i]-have[th.file], tg[i])
	}
	t.Logf("%d donnes visées, %d donnes tirées pour les fréquences\n%s", total, sample, b.String())
	if mode != "write" {
		return
	}

	seen := map[string]bool{}
	files, _ := filepath.Glob(filepath.Join(themeDir, "*.pbn"))
	for _, f := range files {
		text, _ := os.ReadFile(f)
		deals, err := ParsePBNBoards(text)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range deals {
			seen[dealKey(d)] = true
		}
	}
	for i, th := range sefThemes {
		add := tg[i] - have[th.file]
		if add <= 0 {
			continue
		}
		path := filepath.Join(themeDir, th.file)
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		event := eventPrefix(string(text))
		trng := rand.New(rand.NewSource(seed + int64(i+1)*7919))
		var out strings.Builder
		n, tried := have[th.file], 0
		for added := 0; added < add; {
			tried++
			if tried > 5_000_000 {
				t.Fatalf("%s : %d donnes trouvées sur %d", th.file, added, add)
			}
			d := randomDeal(trng)
			setBoard(d, n+1)
			calls := NewEngine(d).Run()
			if !matchers[i](calls) || seen[dealKey(d)] {
				continue
			}
			seen[dealKey(d)] = true
			n++
			added++
			out.WriteString("\n")
			writeTrainingDeal(&out, event, n, d, calls)
		}
		body := strings.TrimRight(string(text), "\n") + "\n" + out.String()
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s : +%d donnes (%d tirées)", th.file, add, tried)
	}
	// index.json: only the "deals" numbers change, the layout stays.
	text := string(raw)
	for i, th := range sefThemes {
		re := regexp.MustCompile(`("file": "` + regexp.QuoteMeta(th.file) + `"[^}]*"deals": )\d+`)
		if !re.MatchString(text) {
			t.Fatalf("index.json : entrée %s introuvable", th.file)
		}
		text = re.ReplaceAllString(text, "${1}"+strconv.Itoa(tg[i]))
	}
	if err := os.WriteFile(idxPath, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func dealKey(d *Deal) string {
	var parts []string
	for _, h := range d.Hands {
		parts = append(parts, handPBN(h))
	}
	return strings.Join(parts, " ")
}

func handPBN(h *Hand) string {
	return h.Suits[Spades] + "." + h.Suits[Hearts] + "." + h.Suits[Diamonds] + "." + h.Suits[Clubs]
}

// eventPrefix: the series' [Event] without its « - Donne n ».
func eventPrefix(text string) string {
	m := regexp.MustCompile(`\[Event "([^"]*?)( - Donne \d+)?"\]`).FindStringSubmatch(text)
	if m == nil {
		return "Entrainement"
	}
	return m[1]
}

var commentUnsafe = strings.NewReplacer("{", "(", "}", ")", "|", "/")

func callComment(sc SeatCall, h *Hand) string {
	f := newFeatures(h)
	shape := fmt.Sprintf("%d-%d-%d-%d", h.Len(Spades), h.Len(Hearts), h.Len(Diamonds), h.Len(Clubs))
	sep := func(s string) string {
		s = strings.TrimSpace(commentUnsafe.Replace(s))
		if strings.HasSuffix(s, ".") || strings.HasSuffix(s, "!") || strings.HasSuffix(s, "?") {
			return s + " "
		}
		return s + ". "
	}
	fr := sep(sc.Rule.Meaning) + fmt.Sprintf("Ici %dH (%d HL), %s.", f.hcp, f.hl, shape)
	en := sep(sc.Rule.MeaningEN) + fmt.Sprintf("Here %d HCP (%d HL), %s.", f.hcp, f.hl, shape)
	return fr + " | " + en
}

// writeTrainingDeal writes one board in the layout of the existing series:
// tags, then the auction four calls a line, each call followed by its comment.
// A pass is commented only once its pair has bid.
func writeTrainingDeal(b *strings.Builder, event string, n int, d *Deal, calls []SeatCall) {
	dealer := seatNames[d.Dealer]
	var hands []string
	for k := range 4 {
		hands = append(hands, handPBN(d.Hands[(d.Dealer+k)%4]))
	}
	contract, declarer, doubled := finalContract(calls)
	ctr, decl := "Pass", ""
	if contract.IsBid() {
		ctr, decl = contract.Format("en"), seatNames[declarer]
		if doubled {
			ctr += "X"
			for i := len(calls) - 1; i >= 0; i-- {
				if calls[i].Call.Kind == KindRedouble {
					ctr += "X"
					break
				}
				if calls[i].Call.Kind == KindDouble {
					break
				}
			}
		}
	}
	fmt.Fprintf(b, "[Event \"%s - Donne %d\"]\n[Board \"%d\"]\n", event, n, n)
	b.WriteString("[West \"-\"]\n[North \"-\"]\n[East \"-\"]\n[South \"-\"]\n")
	fmt.Fprintf(b, "[Dealer \"%s\"]\n[Vulnerable \"%s\"]\n", dealer, d.VulString())
	fmt.Fprintf(b, "[Deal \"%s:%s\"]\n[Scoring \"MP\"]\n", dealer, strings.Join(hands, " "))
	fmt.Fprintf(b, "[Declarer \"%s\"]\n[Contract \"%s\"]\n[Result \"\"]\n", decl, ctr)
	fmt.Fprintf(b, "[Auction \"%s\"]\n", dealer)
	bid := [2]bool{}
	for i, sc := range calls {
		if sc.Call.Kind != KindPass {
			bid[sideOf(sc.Seat)] = true
		}
		b.WriteString(sc.Call.Format("en"))
		if sc.Rule != nil && (sc.Call.Kind != KindPass || bid[sideOf(sc.Seat)]) {
			b.WriteString(" {" + callComment(sc, d.Hands[sc.Seat]) + "}")
		}
		if i%4 == 3 || i == len(calls)-1 {
			b.WriteString("\n")
		} else {
			b.WriteString(" ")
		}
	}
}
