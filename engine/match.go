package engine

// Choosing a rule: the sequence patterns and the first-match walk of
// tools/python_tools/sef_rules.py (_match, rule_matches, choose), in the
// semantics of SEF_2024_spec.md §6.

import "strings"

// ignoredDouble is the opponents' double of a forcing bid (see bothReadings):
// a pattern may name it, "(X)", but no wildcard stands for it.
const ignoredDouble = "(X)!"

// callBits gives each call of the rule notation (P, X, XX, 1C ... 7NT) its bit
// in a token.
var callBits = func() map[string]uint64 {
	bits := map[string]uint64{"P": 1, "X": 2, "XX": 4}
	for level := '1'; level <= '7'; level++ {
		for _, strain := range []string{"C", "D", "H", "S", "NT"} {
			bits[string(level)+strain] = 1 << len(bits)
		}
	}
	return bits
}()

// seqToken is one place of a sequence or of a pattern. Both are read once, the
// patterns when the rules are loaded, the sequence at each decision: a
// decision then compares bits over thousands of rules, not strings.
type seqToken struct {
	calls   uint64 // the call, or a pattern's alternatives; 0 fits nothing
	theirs  bool   // in parentheses: the opponents' call
	any     bool   // pattern: *
	ignored bool   // sequence: ignoredDouble
}

func parseToken(s string) seqToken {
	if s == "*" {
		return seqToken{any: true}
	}
	tok := seqToken{theirs: strings.HasPrefix(s, "("), ignored: s == ignoredDouble}
	for _, alt := range strings.Split(strings.Trim(s, "()!"), "|") {
		tok.calls |= callBits[alt]
	}
	return tok
}

// parseTokens reads a sequence, or the calls of a pattern.
func parseTokens(seq []string) []seqToken {
	out := make([]seqToken, len(seq))
	for i, s := range seq {
		out[i] = parseToken(s)
	}
	return out
}

// pattern is one sequence pattern of a rule.
type pattern struct {
	tokens   []seqToken
	anyStart bool // ** or BW:x : any start (zero or more calls)
	bw       bool // BW:x : applies only when trump is the agreed one
	trump    string
	passes   bool // starts with P: sees the pair's initial passes
}

func parsePattern(text string) pattern {
	var p pattern
	fields := strings.Fields(text)
	if len(fields) > 0 {
		head := fields[0]
		p.passes = head == "P"
		p.anyStart = head == "**"
		if trump, ok := strings.CutPrefix(head, "BW:"); ok {
			p.bw, p.trump, p.anyStart = true, trump, true
		}
		if p.anyStart {
			fields = fields[1:]
		}
	}
	p.tokens = parseTokens(fields)
	return p
}

// matches reports whether the pattern fits a sequence.
func (p *pattern) matches(s []seqToken) bool {
	skipped := len(s) - len(p.tokens)
	if skipped < 0 || (skipped > 0 && !p.anyStart) {
		return false
	}
	for i := range p.tokens {
		pt, st := &p.tokens[i], &s[skipped+i]
		if pt.any {
			if st.ignored {
				return false
			}
		} else if pt.theirs != st.theirs || pt.calls&st.calls == 0 {
			return false
		}
	}
	for i := range skipped {
		if s[i].ignored {
			return false
		}
	}
	return true
}

// reading is a sequence ready to be matched: whole, and without the pair's
// initial passes.
type reading struct{ whole, stripped []seqToken }

func newReading(seq []string) *reading {
	r := &reading{whole: parseTokens(seq)}
	r.stripped = r.whole
	for len(r.stripped) > 0 && r.stripped[0].calls == callBits["P"] && !r.stripped[0].theirs {
		r.stripped = r.stripped[1:]
	}
	return r
}

// seqMatches reports whether one of the rule's patterns fits the sequence seen
// by the bidding pair. trump is the pair's agreed suit, "" if none.
func (r *Rule) seqMatches(seq *reading, trump string) bool {
	for i := range r.patterns {
		p := &r.patterns[i]
		if p.bw && (trump == "" || p.trump != trump) {
			continue
		}
		target := seq.stripped
		if p.passes {
			target = seq.whole
		}
		if p.matches(target) {
			return true
		}
	}
	return false
}

// choose returns the first rule that applies, or nil: the sequence uncoded.
func (rs *RuleSet) choose(seq []string, f *features, options map[string]bool, trump string) *Rule {
	r, _ := rs.chooseEither(seq, nil, f, options, trump)
	return r
}

// chooseEither is choose for a sequence that reads two ways: as seen, or, when
// without is not nil, without the doubles of the pair's forcing bids. The
// first rule that fits either reading applies; ignored reports that it fits
// the second one only.
func (rs *RuleSet) chooseEither(seq, without []string, f *features, options map[string]bool, trump string) (r *Rule, ignored bool) {
	seen := newReading(seq)
	var second *reading
	if without != nil {
		second = newReading(without)
	}
	for _, r := range rs.Rules {
		if r.Option != "" && !options[r.Option] {
			continue
		}
		ignored := false
		if !r.seqMatches(seen, trump) {
			if second == nil || !r.seqMatches(second, trump) {
				continue
			}
			ignored = true
		}
		v, err := r.cond.eval(f)
		if err == nil && v.truthy() {
			return r, ignored
		}
	}
	return nil, false
}
