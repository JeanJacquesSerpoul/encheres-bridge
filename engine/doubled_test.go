package engine

// The double of a forcing bid (Stayman, a transfer, a fourth suit...): where
// no rule covers the doubled sequence, the pair carries on as if the opponent
// had passed (undoubled, in auction.go).

import (
	"os"
	"sort"
	"strings"
	"testing"
)

// TestDoubledForcingBidGetsItsAnswer doubles every forcing bid of the holdout
// deals' auctions: whenever the partner had an answer over a pass, he has one
// over the double.
func TestDoubledForcingBidGetsItsAnswer(t *testing.T) {
	rs := loadTestRules(t)
	doubled, direct, silent := 0, 0, map[string]int{}
	for _, b := range loadDeals(t, parHoldoutData) {
		d := b.parse(t)
		calls := NewEngine(d).Run()
		trump := [2]string{}
		for i, c := range calls {
			if c.Rule != nil && c.Rule.Trump != "" {
				trump[sideOf(c.Seat)] = c.Rule.Trump
			}
			if i+2 >= len(calls) || !c.Call.IsBid() || !contextForcing[ruleForcing(c)] ||
				calls[i+1].Call.Kind != KindPass || calls[i+2].Rule == nil {
				continue
			}
			history := append([]SeatCall{}, calls[:i+2]...)
			history[i+1] = SeatCall{Seat: calls[i+1].Seat, Call: Call{Kind: KindDouble}}
			seat := calls[i+2].Seat
			f := newFeatures(d.Hands[seat])
			f.vul, f.oppVul = d.Vul[sideOf(seat)], d.Vul[1-sideOf(seat)]
			f.seat = (seat-d.Dealer+4)%4 + 1
			setContext(f, history, seat)
			doubled++
			r, without := rs.chooseAfter(history, seat, f, map[string]bool{}, trump[sideOf(seat)])
			switch {
			case r == nil:
				silent[c.Rule.ID]++
			case !without:
				direct++
			}
		}
	}
	if doubled < 500 {
		t.Fatalf("%d enchères forcing contrées seulement", doubled)
	}
	t.Logf("%d enchères forcing contrées : %d réponses prévues par une règle, %d par le contre ignoré",
		doubled, direct, doubled-direct-len(silent))
	ids := []string{}
	for id := range silent {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) > 0 {
		t.Errorf("sans réponse sur le contre : %s", strings.Join(ids, ", "))
	}
}

func ruleForcing(c SeatCall) string {
	if c.Rule == nil {
		return ""
	}
	return c.Rule.Forcing
}

// TestDoubledStaymanAuction: whole auctions against a pair that doubles
// artificial bids for the lead. The answer comes, the later calls still read
// the sequence, and no forcing bid is left to play doubled.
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
