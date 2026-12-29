package engine

// The double of a forcing bid (Stayman, a transfer, a fourth suit...): the pair
// carries on as if the opponent had passed (bothReadings, in auction.go).

import (
	"os"
	"strings"
	"testing"
)

// TestDoubledForcingBidChangesNothing doubles each forcing bid of the holdout
// deals' uncontested auctions, and lets the pair finish: every later call is
// the one it makes over a pass.
func TestDoubledForcingBidChangesNothing(t *testing.T) {
	rs := loadTestRules(t)
	doubled := 0
	for _, b := range loadDeals(t, parHoldoutData) {
		d := b.parse(t)
		calls := NewEngine(d).Run()
		for i, c := range calls {
			if !c.Call.IsBid() || !contextForcing[ruleForcing(c)] || !uncontested(calls[i+1:], c.Seat) {
				continue
			}
			doubled++
			history := append([]SeatCall{}, calls[:i+1]...)
			history = append(history, SeatCall{Seat: (c.Seat + 1) % 4, Call: Call{Kind: KindDouble}})
			trump := ""
			for _, o := range history {
				if o.Rule != nil && o.Rule.Trump != "" && sideOf(o.Seat) == sideOf(c.Seat) {
					trump = o.Rule.Trump
				}
			}
			for k := i + 2; k < len(calls); k++ {
				sc := SeatCall{Seat: calls[k].Seat, Call: passCall}
				if sideOf(sc.Seat) == sideOf(c.Seat) {
					f := newFeatures(d.Hands[sc.Seat])
					f.vul, f.oppVul = d.Vul[sideOf(sc.Seat)], d.Vul[1-sideOf(sc.Seat)]
					f.seat = (sc.Seat-d.Dealer+4)%4 + 1
					setContext(f, history, sc.Seat)
					if r, _ := rs.chooseAfter(history, sc.Seat, f, map[string]bool{}, trump); r != nil {
						sc.Rule, sc.Call = r, r.Call
						if r.Trump != "" {
							trump = r.Trump
						}
					}
				}
				if sc.Rule != calls[k].Rule {
					t.Errorf("%s, %s contré : %s au lieu de %s\n %s", b.ID, c.Rule.ID,
						ruleToken(sc.Call), ruleToken(calls[k].Call), formatAuction(calls))
					break
				}
				history = append(history, sc)
			}
		}
	}
	if doubled < 500 {
		t.Fatalf("%d enchères forcing contrées seulement", doubled)
	}
	t.Logf("%d enchères forcing contrées", doubled)
}

// uncontested reports whether the opponents of seat only pass in calls.
func uncontested(calls []SeatCall, seat int) bool {
	for _, c := range calls {
		if sideOf(c.Seat) != sideOf(seat) && c.Call.Kind != KindPass {
			return false
		}
	}
	return true
}

// TestWildcardsRefuseTheIgnoredDouble: a rule written for the double goes by
// the file's order, and a generic one does not count it as a call.
func TestWildcardsRefuseTheIgnoredDouble(t *testing.T) {
	seen := parseTokens([]string{"1NT", "2C", ignoredDouble, "2H"})
	for text, want := range map[string]bool{
		"1NT 2C (X) 2H": true,
		"** (X) 2H":     true,
		"* * * 2H":      false,
		"** 2H":         false,
	} {
		p := parsePattern(text)
		if got := p.matches(seen); got != want {
			t.Errorf("%s : %v, attendu %v", text, got, want)
		}
	}
}

func ruleForcing(c SeatCall) string {
	if c.Rule == nil {
		return ""
	}
	return c.Rule.Forcing
}

// TestDoubledStaymanAuction: whole auctions against a pair that doubles
// artificial bids for the lead. The answer comes, and no forcing bid is left to
// play doubled.
func TestDoubledStaymanAuction(t *testing.T) {
	sef := loadTestRules(t)
	yaml, err := os.ReadFile("../cli/systems/sef/rules.yaml")
	if err != nil {
		t.Fatal(err)
	}
	lead := ""
	for _, s := range []string{"C", "D", "H", "S"} {
		lead += "\n- {id: lead." + s + ", seq: \"** (2" + s + "|3" + s + "|4" + s + ")\", call: X, cond: \"" + s +
			" >= 5 and hcp >= 10\", forcing: PEN, meaning: x, meaning_en: x, status: infere}"
	}
	doubler, err := LoadRules(append(yaml, lead...))
	if err != nil {
		t.Fatal(err)
	}
	run := func(d *Deal) []SeatCall {
		e := &Engine{deal: d, rules: [2]*RuleSet{sef, doubler}, options: map[string]bool{}}
		return e.Run()
	}
	d := mustParsePBN(t, `[Dealer "N"]
[Vulnerable "None"]
[Deal "N:98.AQT54.AT2.A86 A653.J87.J9843.2 KJT7.63.Q76.JT97 Q42.K92.K5.KQ543"]`)
	const want = "N:1SA E:Passe S:2T W:X N:2C"
	if got := formatAuction(run(d)); !strings.HasPrefix(got, want) {
		t.Errorf("enchères :\n %s\nattendu :\n %s …", got, want)
	}
	used := 0
	for _, b := range loadDeals(t, parHoldoutData) {
		calls := run(b.parse(t))
		for _, c := range calls {
			if c.Undoubled {
				used++
				break
			}
		}
		if id := passedOut(calls, 0); id != "" {
			t.Errorf("%s : %s joué contré\n %s", b.ID, id, formatAuction(calls))
		}
	}
	if used == 0 {
		t.Error("aucune enchère forcing contrée : le test n'éprouve rien")
	}
	t.Logf("%d donnes où un contre est ignoré", used)
}

// TestWeakTwoFeatureIsForcing: over 2♥ – 2SA – 3♦ (maximum, a feature), 14 H
// with a singleton heart go back to 3♥, which opener passes.
func TestWeakTwoFeatureIsForcing(t *testing.T) {
	loadTestRules(t)
	d := mustParsePBN(t, `[Dealer "S"]
[Vulnerable "None"]
[Deal "N:Q3.763.AQ543.A84 AKJT94.K.T92.QJ7 875.Q54.J76.K952 62.AJT982.K8.T63"]`)
	const want = "S:Passe W:2C N:Passe E:2SA S:Passe W:3K N:Passe E:3C S:Passe W:Passe N:Passe"
	if got := formatAuction(NewEngine(d).Run()); got != want {
		t.Errorf("enchères :\n %s\nattendu :\n %s", got, want)
	}
}

// TestReverseOverOvercallGetsAnAnswer: 1♣ 1♥ (1♠) 2♦ is forcing; responder
// used to pass it as a « minimum ».
func TestReverseOverOvercallGetsAnAnswer(t *testing.T) {
	loadTestRules(t)
	d := mustParsePBN(t, `[Dealer "E"]
[Vulnerable "NS"]
[Deal "N:AKQ42.764.K7.K86 J3.A.AT82.AQJ753 T9.Q85.9654.T942 8765.KJT932.QJ3."]`)
	const want = "E:1T S:Passe W:1C N:1P E:2K S:Passe W:4C"
	if got := formatAuction(NewEngine(d).Run()); !strings.HasPrefix(got, want) {
		t.Errorf("enchères :\n %s\nattendu :\n %s …", got, want)
	}
}
