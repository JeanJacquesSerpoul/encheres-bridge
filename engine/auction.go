package engine

// The auction: the four hands bid in turn from the dealer, each call the first
// rule that applies to the sequence its pair sees -- a port of
// generate_auction() and _legal() in tools/python_tools/pbn_auction.py.

import "strings"

// maxCalls caps an auction, as pbn_auction.py does; three passes end any real
// one long before.
const maxCalls = 60

// fallback says why a call was not given by a rule.
type fallback int

const (
	byRule    fallback = iota
	noRule             // no rule covers the sequence: pass by default
	illegalBy          // the rule found gives an illegal call: pass by default
)

// SeatCall is a call as recorded in the auction.
type SeatCall struct {
	Seat   int
	Call   Call
	Rule   *Rule    // the rule that gave the call, nil for a default pass
	Why    fallback // why there is no rule
	Denied *Rule    // illegalBy: the rule whose call was illegal
	Seq    []string // the sequence the pair saw, in rule notation
	// Undoubled: the rule covers Seq without the opponents' double of a forcing
	// bid of the pair (see bothReadings).
	Undoubled bool
	Trace     []traceStep
}

// Engine bids one deal, each pair with its rule set (N/S = 0, E/W = 1): the
// same one for both, except in a match between two versions of the rules
// (par_match_test.go).
type Engine struct {
	deal    *Deal
	rules   [2]*RuleSet
	options map[string]bool
}

// NewEngine prepares the auction of a deal with the rules loaded by SetRules
// (an empty set if none: every call is then a default pass).
func NewEngine(deal *Deal) *Engine {
	rs := activeRules.Load()
	if rs == nil {
		rs = &RuleSet{}
	}
	return &Engine{deal: deal, rules: [2]*RuleSet{rs, rs}, options: map[string]bool{}}
}

func sideOf(seat int) int { return seat % 2 }

// ruleToken writes a call the way the rules do: P, X, XX, 1C ... 7NT.
func ruleToken(c Call) string {
	switch c.Kind {
	case KindPass:
		return "P"
	case KindDouble:
		return "X"
	case KindRedouble:
		return "XX"
	}
	return c.Format("en")
}

// pairSequence is the auction as the pair of `seat` reads it: its own calls,
// passes included, and the opponents' calls in parentheses, their passes left
// out.
func pairSequence(history []SeatCall, seat int) []string {
	seq := []string{}
	for _, sc := range history {
		switch {
		case sideOf(sc.Seat) == sideOf(seat):
			seq = append(seq, ruleToken(sc.Call))
		case sc.Call.Kind != KindPass:
			seq = append(seq, "("+ruleToken(sc.Call)+")")
		}
	}
	return seq
}

// bothReadings is the auction as the pair of seat reads it: pairSequence, and,
// when an opponent doubled a forcing bid of the pair (Stayman, a transfer, a
// fourth suit...), the same without that double. The bid still asks its
// question: unless a rule says what the double changes, the pair carries on as
// if the opponent had passed. In the first reading the double is marked
// (ignoredDouble), so that a generic rule does not take it for one more call.
// without is nil when there is no such double.
func bothReadings(history []SeatCall, seat int) (seen, without []string) {
	var last *Rule // of the last bid
	found := false
	for _, c := range history {
		if c.Call.IsBid() {
			last = c.Rule
		}
		ours := sideOf(c.Seat) == sideOf(seat)
		tok := pairSequence([]SeatCall{c}, seat)
		if c.Call.Kind == KindDouble && !ours && last != nil && contextForcing[last.Forcing] {
			found = true
			seen = append(seen, ignoredDouble)
			continue
		}
		seen, without = append(seen, tok...), append(without, tok...)
	}
	if !found {
		without = nil
	}
	return seen, without
}

// chooseAfter is the rule the seat follows after history. ignored reports that
// it only covers the sequence without the double of a forcing bid.
func (rs *RuleSet) chooseAfter(history []SeatCall, seat int, f *features, options map[string]bool, trump string) (r *Rule, ignored bool) {
	seen, without := bothReadings(history, seat)
	return rs.chooseEither(seen, without, f, options, trump)
}

// legalCall reports whether seat may make call after history.
func legalCall(call Call, history []SeatCall, seat int) bool {
	if call.Kind == KindPass {
		return true
	}
	var last *SeatCall
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Call.Kind != KindPass {
			last = &history[i]
			break
		}
	}
	if call.Kind == KindDouble || call.Kind == KindRedouble {
		if last == nil || sideOf(last.Seat) == sideOf(seat) {
			return false
		}
		if call.Kind == KindDouble {
			return last.Call.Kind == KindBid
		}
		return last.Call.Kind == KindDouble
	}
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Call.IsBid() {
			return call.higherThan(history[i].Call)
		}
	}
	return true
}

func auctionOver(history []SeatCall) bool {
	n := len(history)
	anyBid := false
	for _, sc := range history {
		if sc.Call.Kind != KindPass {
			anyBid = true
			break
		}
	}
	if !anyBid {
		return n >= 4
	}
	return n >= 3 && history[n-1].Call.Kind == KindPass && history[n-2].Call.Kind == KindPass &&
		history[n-3].Call.Kind == KindPass
}

// contextForcing are the forcing kinds read as p_forcing.
var contextForcing = map[string]bool{"F1": true, "FM": true, "REL": true, "ASK": true, "TO": true}

// natural reports whether a chosen rule names its suit naturally: neither
// alerted nor marked natural: false.
func natural(r *Rule) bool { return r != nil && !r.Alert && r.Natural }

// setContext fills f's auction context, seen by seat, from the calls so far
// (sef_rules.py context, SEF_2024_spec.md): lvl, p_suit, p_len, p_forcing.
func setContext(f *features, history []SeatCall, seat int) {
	f.lvl, f.pSuit, f.pLen, f.pForcing = 0, "", 0, false
	opening := -1
	for i, c := range history {
		if c.Call.Kind == KindBid {
			f.lvl = max(f.lvl, c.Call.Level)
			if opening < 0 {
				opening = i
			}
		}
	}
	partner := (seat + 2) % 4
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Seat == partner {
			f.pForcing = history[i].Rule != nil && contextForcing[history[i].Rule.Forcing]
			break
		}
	}
	isSuit := func(c SeatCall) bool {
		return c.Seat == partner && c.Call.Kind == KindBid && c.Call.Strain != SNoTrump && natural(c.Rule)
	}
	for i := len(history) - 1; i >= 0; i-- {
		c := history[i]
		if !isSuit(c) {
			continue
		}
		f.pSuit = string("CDHS"[c.Call.Strain])
		switch {
		case i == opening && c.Call.Level == 1 && (c.Call.Strain == SHearts || c.Call.Strain == SSpades):
			f.pLen = 5
		case i == opening && c.Call.Level == 1:
			f.pLen = 4
		case i == opening:
			f.pLen = 6
		case sideOf(c.Seat) != sideOf(history[opening].Seat):
			f.pLen = 5
		default:
			f.pLen = 4
		}
		again := 0
		for _, o := range history {
			if isSuit(o) && o.Call.Strain == c.Call.Strain {
				again++
			}
		}
		if again >= 2 {
			f.pLen = min(max(f.pLen+1, 5), 6)
		}
		break
	}
}

// Run bids the deal from the dealer until the auction ends.
func (e *Engine) Run() []SeatCall {
	var feats [4]*features
	for seat, h := range e.deal.Hands {
		feats[seat] = newFeatures(h)
		feats[seat].vul = e.deal.Vul[sideOf(seat)]
		feats[seat].oppVul = e.deal.Vul[1-sideOf(seat)]
		feats[seat].seat = (seat-e.deal.Dealer+4)%4 + 1
	}
	trump := [2]string{} // agreed suit per pair (N/S = 0, E/W = 1)
	var history []SeatCall
	for i := range maxCalls {
		seat := (e.deal.Dealer + i) % 4
		seq := pairSequence(history, seat)
		sc := SeatCall{Seat: seat, Call: passCall, Seq: seq}
		setContext(feats[seat], history, seat)
		r, ignored := e.rules[sideOf(seat)].chooseAfter(history, seat, feats[seat], e.options, trump[sideOf(seat)])
		sc.Undoubled = ignored
		switch {
		case r == nil:
			sc.Why = noRule
		case !legalCall(r.Call, history, seat):
			sc.Why, sc.Denied = illegalBy, r
		default:
			sc.Rule, sc.Call = r, r.Call
			if r.Trump != "" {
				trump[sideOf(seat)] = r.Trump
			}
		}
		sc.Trace = traceCall(&sc, feats[seat])
		history = append(history, sc)
		if auctionOver(history) {
			break
		}
	}
	return history
}

// comment is the call's explanation in the response language: the rule's
// meaning, or why the pass was a default one.
func (sc *SeatCall) comment(lang string) string {
	fr := lang == "fr"
	switch {
	case sc.Rule != nil && fr:
		return sc.Rule.Meaning
	case sc.Rule != nil:
		return sc.Rule.MeaningEN
	case sc.Why == illegalBy && fr:
		return "passe par défaut (la règle " + sc.Denied.ID + " donnerait " + sc.Denied.CallText + ", illégal)"
	case sc.Why == illegalBy:
		return "default pass (rule " + sc.Denied.ID + " would give " + sc.Denied.CallText + ", which is illegal)"
	case fr:
		return "passe par défaut (aucune règle pour cette séquence)"
	}
	return "default pass (no rule for this sequence)"
}

// formatSeq writes a pair's sequence with the calls of the response language,
// the opponents' still in parentheses.
func formatSeq(seq []string, lang string) string {
	out := make([]string, len(seq))
	for i, tok := range seq {
		inner := strings.Trim(tok, "()")
		c := parseRuleCall(inner)
		if inner != tok {
			out[i] = "(" + c.Format(lang) + ")"
		} else {
			out[i] = c.Format(lang)
		}
	}
	return strings.Join(out, " ")
}
