package engine

// A team-of-four match between two versions of a system's rules (see
// tools/par/README.md, « Match entre deux versions des règles »).
//
// The bench measures a distance to the par, which counts as a loss whatever a
// side takes from the other: doubling an overbid moves the score away from
// the par. Here each deal is played at two tables, the new rules sitting
// North-South at the first and East-West at the second, against the old ones;
// the difference, in IMPs, says which version beats the other.
//
// It is a harness, not an assertion: it is skipped unless PAR_MATCH_RULES
// names the old rules.yaml (tools/par/match.sh does it). PAR_MATCH_OUT=<file>
// lists the deals that differ, and like PAR_BENCH_OUT gets the system's id
// before its extension when that is not the default one.

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
)

// parHoldoutData holds deals no threshold was tuned on. They outnumber the
// bench: a change touches so few deals that a smaller set could not tell a real
// gain from an overfitted one.
const parHoldoutData = "testdata/par_holdout.jsonl.gz"

// holdoutSample is how many of them the tests of ./engine replay on every run;
// only the match plays them all.
const holdoutSample = 2000

func loadHoldoutSample(t *testing.T) []benchDeal {
	t.Helper()
	return loadDeals(t, parHoldoutData)[:holdoutSample]
}

// matchResult is one deal whose two tables bid differently.
type matchResult struct {
	Board string `json:"board"`
	PBN   string `json:"pbn"`
	// NS, EW: the auctions with the new rules North-South, then East-West.
	NS      string `json:"ns"`
	EW      string `json:"ew"`
	ScoreNS int    `json:"scoreNS"` // both seen from North-South
	ScoreEW int    `json:"scoreEW"`
	IMP     int    `json:"imp"` // seen from the new rules
	// Rule is the new rules' choice at the first call where the tables part
	// ("" for a default pass).
	Rule string `json:"rule"`
	// Gap is the old rules' forcing bid left to play doubled, "" if none: the
	// partner passed for want of a rule, so the gain is a hole in the old
	// rules, not a merit of the new ones (see passedOut).
	Gap string `json:"gap,omitempty"`
}

// passedOut is the rule of the final contract when it is a forcing bid that
// the old rules' pair let play doubled: a Stayman or a transfer doubled for
// the lead, that its opener passes because no rule answers it, doubled or not
// (bothReadings). "" otherwise.
func passedOut(calls []SeatCall, was int) string {
	contract, declarer, doubled := finalContract(calls)
	if declarer < 0 || !contract.IsBid() || !doubled || sideOf(declarer) != was {
		return ""
	}
	for i := len(calls) - 1; i >= 0; i-- {
		if c := calls[i]; c.Call.IsBid() {
			if c.Rule != nil && forcingKinds[c.Rule.Forcing] {
				return c.Rule.ID
			}
			return ""
		}
	}
	return ""
}

// playMatch plays one deal at both tables; ok is false when they bid alike.
func playMatch(b *benchDeal, d *Deal, was, now *RuleSet) (m matchResult, ok bool) {
	table := func(rules [2]*RuleSet) ([]SeatCall, benchResult) {
		e := &Engine{deal: d, rules: rules, options: map[string]bool{}}
		calls := e.Run()
		return calls, scoreAuction(b, d, calls)
	}
	nsCalls, ns := table([2]*RuleSet{now, was})
	ewCalls, ew := table([2]*RuleSet{was, now})
	if ns.Auction == ew.Auction {
		return m, false
	}
	m = matchResult{Board: b.ID, PBN: b.Deal, NS: ns.Auction, EW: ew.Auction,
		ScoreNS: ns.Score, ScoreEW: ew.Score, IMP: imps(ns.Score - ew.Score)}
	if m.Gap = passedOut(nsCalls, 1); m.Gap == "" {
		m.Gap = passedOut(ewCalls, 0)
	}
	for i := range min(len(nsCalls), len(ewCalls)) {
		if nsCalls[i].Call == ewCalls[i].Call {
			continue
		}
		// Up to here both tables bid alike: the seat that parts holds the new
		// rules at one table and the old ones at the other.
		c := nsCalls[i]
		if sideOf(c.Seat) == 1 {
			c = ewCalls[i]
		}
		if c.Rule != nil {
			m.Rule = c.Rule.ID
		}
		break
	}
	return m, true
}

// runMatch plays every deal and returns those that differ, in bench order.
func runMatch(t *testing.T, deals []benchDeal, was, now *RuleSet) []matchResult {
	t.Helper()
	parsed := make([]*Deal, len(deals))
	for i := range deals {
		parsed[i] = deals[i].parse(t)
	}
	played := make([]*matchResult, len(deals))
	var wg sync.WaitGroup
	workers := runtime.GOMAXPROCS(0)
	for w := range workers {
		wg.Go(func() {
			for i := w; i < len(deals); i += workers {
				if m, ok := playMatch(&deals[i], parsed[i], was, now); ok {
					played[i] = &m
				}
			}
		})
	}
	wg.Wait()
	var out []matchResult
	for _, m := range played {
		if m != nil {
			out = append(out, *m)
		}
	}
	return out
}

// matchTally adds up a set of deals.
type matchTally struct{ n, won, lost, imp, squares int }

func (y *matchTally) add(imp int) {
	y.n++
	y.imp += imp
	y.squares += imp * imp
	if imp > 0 {
		y.won++
	} else if imp < 0 {
		y.lost++
	}
}

// describeMatch: the total and its standard error (that of a sum over all the
// deals, the ones bid alike counting for zero), then the rules behind it.
func describeMatch(name string, deals int, results []matchResult) string {
	var total, gaps matchTally
	byRule := map[string]*matchTally{}
	for _, m := range results {
		total.add(m.IMP)
		if m.Gap != "" {
			gaps.add(m.IMP)
		}
		id := m.Rule
		if id == "" {
			id = "(passe par défaut)"
		}
		if byRule[id] == nil {
			byRule[id] = &matchTally{}
		}
		byRule[id].add(m.IMP)
	}
	n := float64(max(deals, 1))
	sum := float64(total.imp)
	stderr := math.Sqrt(max(float64(total.squares)-sum*sum/n, 0))
	var b strings.Builder
	fmt.Fprintf(&b, "%s : %d donnes, %+d IMP pour les nouvelles règles (erreur type %.0f), %d donnes enchéries autrement, %d gagnées, %d perdues",
		name, deals, total.imp, stderr, total.n, total.won, total.lost)
	if gaps.n > 0 {
		fmt.Fprintf(&b, "\n  dont %+d IMP sur %d donnes où les anciennes règles laissent jouer contrée leur propre enchère forcing :"+
			" un trou chez elles, à ne pas compter comme un gain (reste %+d IMP)", gaps.imp, gaps.n, total.imp-gaps.imp)
	}
	ids := make([]string, 0, len(byRule))
	for id := range byRule {
		ids = append(ids, id)
	}
	size := func(id string) int { return max(byRule[id].imp, -byRule[id].imp) }
	sort.Slice(ids, func(i, j int) bool {
		return size(ids[i]) > size(ids[j]) || size(ids[i]) == size(ids[j]) && ids[i] < ids[j]
	})
	for i, id := range ids {
		if i == 25 {
			fmt.Fprintf(&b, "\n  … et %d autres règles", len(ids)-i)
			break
		}
		y := byRule[id]
		fmt.Fprintf(&b, "\n  %+6d IMP  %4d donnes  %4d gagnées  %4d perdues  %s", y.imp, y.n, y.won, y.lost, id)
	}
	return b.String()
}

func TestParMatch(t *testing.T) {
	path := os.Getenv("PAR_MATCH_RULES")
	if path == "" {
		t.Skip("PAR_MATCH_RULES=<ancien rules.yaml> joue le match (voir tools/par/match.sh)")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	was, err := LoadRules(data)
	if err != nil {
		t.Fatalf("%s : %v", path, err)
	}
	forEachSystem(t, func(t *testing.T, s *testSystem) {
		var all []matchResult
		for _, set := range []struct{ name, path string }{{"banc", parBenchData}, {"contrôle", parHoldoutData}} {
			deals := loadDeals(t, set.path)
			results := runMatch(t, deals, was, s.Rules)
			t.Log(describeMatch(set.name, len(deals), results))
			all = append(all, results...)
		}
		if out := os.Getenv("PAR_MATCH_OUT"); out != "" {
			if s.ID != defaultSystem {
				out = strings.TrimSuffix(out, filepath.Ext(out)) + "." + s.ID + filepath.Ext(out)
			}
			writeJSON(t, out, all)
			t.Logf("donnes enchéries autrement écrites dans %s", out)
		}
	})
}

// TestMatchSeesWhoGains: rules that double what the old ones let play win the
// deal whichever side holds them, and equal rules draw.
func TestMatchSeesWhoGains(t *testing.T) {
	load := func(double string) *RuleSet {
		rs, err := LoadRules([]byte(`
- {id: open, seq: "", call: 7NT, cond: "seat == 1", forcing: SO, meaning: x, meaning_en: x, status: infere}
` + double))
		if err != nil {
			t.Fatal(err)
		}
		return rs
	}
	was := load("")
	now := load(`- {id: dbl, seq: "(7NT)", call: X, cond: "true", forcing: PEN, meaning: x, meaning_en: x, status: infere}`)
	deal := loadHoldoutSample(t)[0]
	for _, dealer := range []string{"N", "E"} {
		b := deal
		b.Dealer = dealer
		d := b.parse(t)
		m, ok := playMatch(&b, d, was, now)
		if !ok || m.IMP <= 0 || m.Rule != "dbl" {
			t.Errorf("donneur %s : %+v (différent : %v), attendu un gain dû à dbl", dealer, m, ok)
		}
		if m, _ := playMatch(&b, d, now, was); m.IMP >= 0 {
			t.Errorf("donneur %s, rôles échangés : %+d IMP, attendu une perte", dealer, m.IMP)
		}
		if _, ok := playMatch(&b, d, now, now); ok {
			t.Errorf("donneur %s : les mêmes règles enchérissent autrement aux deux tables", dealer)
		}
	}
}

// TestMatchFlagsPassedForcingBid: a doubled Stayman that opener passes for want
// of a rule is reported as a hole, whichever side holds the new rules. The
// rules have no answer at all: with one, the engine ignores the double.
func TestMatchFlagsPassedForcingBid(t *testing.T) {
	const system = `
- {id: open, seq: "", call: 1NT, cond: "seat == 1", forcing: NF, meaning: x, meaning_en: x, status: infere}
- {id: stayman, seq: "1NT", call: 2C, cond: "true", forcing: F1, meaning: x, meaning_en: x, status: infere}
`
	load := func(text string) *RuleSet {
		rs, err := LoadRules([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return rs
	}
	was := load(system)
	now := load(system + `- {id: dbl, seq: "(1NT) P (2C)", call: X, cond: "true", forcing: PEN, meaning: x, meaning_en: x, status: infere}`)
	for _, dealer := range []string{"N", "E"} {
		b := loadHoldoutSample(t)[0]
		b.Dealer = dealer
		if m, ok := playMatch(&b, b.parse(t), was, now); !ok || m.Gap != "stayman" {
			t.Errorf("donneur %s : trou %q, attendu stayman (%+v)", dealer, m.Gap, m)
		}
	}
}
