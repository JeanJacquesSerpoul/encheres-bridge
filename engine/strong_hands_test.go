package engine

import (
	"strings"
	"testing"
)

// TestStrongHandsSpeakAgain: a strong hand that partner's silence or minimum
// answer used to pass out.
func TestStrongHandsSpeakAgain(t *testing.T) {
	loadTestRules(t)
	for name, c := range map[string]struct{ deal, start string }{
		"réouverture": {`[Dealer "W"]
[Vulnerable "None"]
[Deal "N:AQJ6.K62..AKQJ53 T9.AQJ85.AJT2.97 43.974.986543.T6 K8752.T3.KQ7.842"]`,
			"W:Passe N:1T E:1C S:Passe W:Passe N:X E:Passe S:2K"},
		"contreur fort": {`[Dealer "N"]
[Vulnerable "None"]
[Deal "N:J8764.2.J86.K943 .AT843.T9432.T86 952.QJ975.AK5.QJ AKQT3.K6.Q7.A752"]`,
			"N:Passe E:Passe S:1C W:X N:Passe E:2K S:Passe W:2P"},
		"barrage 3♠": {`[Dealer "E"]
[Vulnerable "None"]
[Deal "N:AK87653.732.J2.9 9.KT84.T843.Q762 J4.J95.AK96.AJ53 QT2.AQ6.Q75.KT84"]`,
			"E:Passe S:1K W:Passe N:3P E:Passe S:4P"},
		"fit et manche": {`[Dealer "S"]
[Vulnerable "None"]
[Deal "N:J84.T962.J.AK976 KT95.AKQ4.AKQ74. A.J8753.653.Q854 Q7632..T982.JT32"]`,
			"S:Passe W:Passe N:Passe E:1K S:Passe W:Passe N:2T E:X S:Passe W:2P N:Passe E:4P"},
	} {
		if got := formatAuction(NewEngine(mustParsePBN(t, c.deal)).Run()); !strings.HasPrefix(got, c.start) {
			t.Errorf("%s : enchères\n %s\ndébut attendu\n %s", name, got, c.start)
		}
	}
}

// TestAnswersOverInterference: the takeout doubles by opener keep their
// answers when the opponents redouble or raise.
func TestAnswersOverInterference(t *testing.T) {
	rs := loadTestRules(t)
	d := mustParsePBN(t, `[Dealer "N"]
[Vulnerable "None"]
[Deal "N:K874.62.J53.Q982 AQ5.K84.A92.K764 J93.QJT5.Q76.AJT T62.A973.KT84.53"]`)
	for seq, want := range map[string]string{
		"1D (1H) P X":      "1S",
		"1D (1H) P X (XX)": "1S",
		"1D (1H) P X (2H)": "2S",
		"1D P (1H) X (2H)": "2S",
	} {
		r := rs.choose(strings.Fields(seq), newFeatures(d.Hands[0]), nil, "")
		if r == nil || r.CallText != want {
			t.Errorf("%s : %v, attendu %s", seq, r, want)
		}
	}
}

// TestResponderRebidsInCompetition: after an overcall, responder no longer
// passes opener's rebid with game values, a long major or a known fit.
func TestResponderRebidsInCompetition(t *testing.T) {
	rs := loadTestRules(t)
	for name, c := range map[string]struct{ hand, seq, want string }{
		"majeure 6e faible":     {"KJ9762.65.T95.Q7", "1C (1D) 1S 2C", "2S"},
		"majeure 6e, manche":    {"AKJ762.65.A95.72", "1C (1D) 1S 2C", "4S"},
		"3SA avec l'arrêt":      {"KQ76.65.AQ95.J72", "1C (1D) 1S 2C", "3NT"},
		"cue-bid sans l'arrêt":  {"AK762.K65.753.Q7", "1C (1D) 1S 2C", "2D"},
		"minimum : passe":       {"KJ76.K65.9532.72", "1C (1D) 1S 2C", ""},
		"fit trouvé":            {"AQ762.K65.75.KJ7", "1C (1D) 1S 2S", "4S"},
		"l'ouvreur : 3SA":       {"Q4.A52.KJ7.KQ654", "1C (1D) 1S 2C 2D", "3NT"},
		"l'ouvreur : fit 3e":    {"Q42.A52.87.AKJ65", "1C (1D) 1S 2C 2D", "4S"},
		"l'ouvreur : ni l'un":   {"Q4.A52.876.AKJ65", "1C (1D) 1S 2C 2D", "3C"},
		"refuse l'invitation":   {"Q4.K52.Q76.AJ765", "1C (1D) 1S 2C 2NT", ""},
		"accepte l'invitation":  {"Q4.K52.Q76.AKJ65", "1C (1D) 1S 2C 2NT", "3NT"},
		"après le contre : 3SA": {"K76.K65.AQ95.J72", "1D (1H) X 2D", "3NT"},
		// redemandes fortes de l'ouvreur et leurs suites
		"ouvreur : fit minimum":     {"KJ76.A65.75.AJ72", "1C (1D) 1S", "2S"},
		"ouvreur : fit fort":        {"KQ76.A65.72.AQJ7", "1C (1D) 1S", "3S"},
		"ouvreur : fit très fort":   {"AKQ7.A65.7.AKJ72", "1C (1D) 1S", "4S"},
		"ouvreur : 18-19 H":         {"K7.AQ5.KQ7.AJ762", "1C (1D) 1S", "2NT"},
		"ouvreur : couleur 6e":      {"K7.AQ5.72.AKJ762", "1C (1D) 1S", "3C"},
		"ouvreur : bicolore cher":   {"K7.AKJ5.7.AQJ762", "1C (1D) 1S", "2H"},
		"ouvreur : cue-bid":         {"AQ7.AKJ.752.AQJ7", "1C (1D) 1S", "2D"},
		"ouvreur : après le contre": {"72.AQ65.AKQ72.K7", "1D (1S) X", "4H"},
		"répondant : ♥ 6e":          {"72.KQ7652.953.K7", "1C (1S) X 3C", "4H"},
		"répondant : manche à SA":   {"QJ76.K65.9532.72", "1C (1D) 1S 2NT", "3NT"},
		"répondant : minimum":       {"QJ76.965.9532.72", "1C (1D) 1S 3S", ""},
	} {
		d := mustParsePBN(t, "[Dealer \"N\"]\n[Vulnerable \"None\"]\n[Deal \"N:"+completeDeal(c.hand)+"\"]")
		r := rs.choose(strings.Fields(c.seq), newFeatures(d.Hands[0]), nil, "")
		got := ""
		if r != nil {
			got = r.CallText
		}
		if got != c.want {
			t.Errorf("%s : %q, attendu %q", name, got, c.want)
		}
	}
}

// completeDeal deals the 39 remaining cards to the other three hands, so that
// a test can give a single hand.
func completeDeal(hand string) string {
	hands := []string{hand, "", "", ""}
	n := 0
	for suit, held := range strings.Split(hand, ".") {
		var rest [3]string
		for _, card := range strings.Split("AKQJT98765432", "") {
			if !strings.Contains(held, card) {
				rest[n/13] += card
				n++
			}
		}
		for i := range rest {
			if suit > 0 {
				hands[i+1] += "."
			}
			hands[i+1] += rest[i]
		}
	}
	return strings.Join(hands, " ")
}

// TestDefenceToRaisedWeakTwo: the defenders act over 2M - 3M, in the direct
// and in the balancing seat.
func TestDefenceToRaisedWeakTwo(t *testing.T) {
	rs := loadTestRules(t)
	for name, c := range map[string]struct{ hand, seq, want string }{
		"contre d'appel":         {"72.AQ65.KQ72.K76", "(2S) P (3S)", "X"},
		"3SA naturel":            {"KJ7.K5.AQ72.KQ76", "(2S) P (3S)", "3NT"},
		"belle couleur":          {"7.K65.A72.AQJ872", "(2S) P (3S)", "4C"},
		"3♠ sur 3♥":              {"AQJ72.65.KQ7.K72", "(2H) P (3H)", "3S"},
		"rien à dire":            {"K72.Q65.KJ72.Q76", "(2S) P (3S)", ""},
		"réveil : couleur":       {"7.KQJ765.A72.J72", "(2S) P (3S) P", "4H"},
		"réveil : pas de contre": {"72.KJ65.KQ72.Q76", "(2S) P (3S) P", ""},
		"réponse : majeure":      {"953.KJ65.J72.976", "(2S) P (3S) X", "4H"},
		"réponse : 3SA":          {"KJ5.J65.Q972.K76", "(2S) P (3S) X", "3NT"},
		"réponse : fit de 3♠":    {"K95.65.A972.K763", "(2H) P (3H) 3S", "4S"},
	} {
		d := mustParsePBN(t, "[Dealer \"N\"]\n[Vulnerable \"None\"]\n[Deal \"N:"+completeDeal(c.hand)+"\"]")
		got := ""
		if r := rs.choose(strings.Fields(c.seq), newFeatures(d.Hands[0]), nil, ""); r != nil {
			got = r.CallText
		}
		if got != c.want {
			t.Errorf("%s : %q, attendu %q", name, got, c.want)
		}
	}
}

// TestOvercallsAfterSimpleRaise: fourth hand after (1M) P (2M), its partner's
// answers, and opener's game tries when the raise is overcalled.
func TestOvercallsAfterSimpleRaise(t *testing.T) {
	rs := loadTestRules(t)
	for name, c := range map[string]struct{ hand, seq, want string }{
		"2♠ sur 2♥":                {"AKJ72.65.K72.J72", "(1H) P (2H)", "2S"},
		"couleur trop faible":      {"J8752.6.KQ72.K72", "(1H) P (2H)", ""},
		"3♥ sur 2♠":                {"7.AQJ765.K72.Q72", "(1S) P (2S)", "3H"},
		"mineure":                  {"72.K6.A72.AQJ872", "(1S) P (2S)", "3C"},
		"contre d'appel":           {"72.AQ65.KQ72.K76", "(1S) P (2S)", "X"},
		"longueur chez eux":        {"K72.AQ65.KQ7.J76", "(1S) P (2S)", ""},
		"main très forte":          {"AK5.AQ65.KQ7.K76", "(1S) P (2S)", "X"},
		"réponse : majeure":        {"953.KJ65.J72.976", "(1S) P (2S) X", "3H"},
		"réponse : propose":        {"KJ65.95.A972.976", "(1H) P (2H) X", "3S"},
		"réponse : manche":         {"5.KJ652.A972.K76", "(1S) P (2S) X", "4H"},
		"réponse : mineure":        {"953.J65.Q9732.76", "(1S) P (2S) X", "3D"},
		"réponse : punitif":        {"KQT93.65.972.976", "(1S) P (2S) X", "P"},
		"fit de 3♥":                {"65.K95.A972.K763", "(1S) P (2S) 3H", "4H"},
		"fit, on dispute":          {"K95.6.QT9752.J63", "(1H) P (2H) 2S (3H)", "3S"},
		"ouvreur : manche":         {"AKJ72.5.AQ72.K76", "1S 2S (3H)", "4S"},
		"ouvreur : contre d'essai": {"AKJ72.K5.Q72.J76", "1S 2S (3C)", "X"},
		"ouvreur : minimum":        {"AKJ72.Q5.Q72.J76", "1S 2S (3C)", "P"},
		"répondant : accepte":      {"Q953.A65.K972.76", "1S 2S (3C) X", "4S"},
		"répondant : refuse":       {"Q53.J65.K972.J76", "1S 2S (3C) X", "3S"},
	} {
		d := mustParsePBN(t, "[Dealer \"N\"]\n[Vulnerable \"None\"]\n[Deal \"N:"+completeDeal(c.hand)+"\"]")
		got := ""
		if r := rs.choose(strings.Fields(c.seq), newFeatures(d.Hands[0]), nil, ""); r != nil {
			got = r.CallText
		}
		if got != c.want {
			t.Errorf("%s : %q, attendu %q", name, got, c.want)
		}
	}
}

// TestDeclinedGameTry: 1M – 2M – 2NT is a try with 16-17 HLD, so opener
// passes the minimum answer and bids game over a maximum one.
func TestDeclinedGameTry(t *testing.T) {
	rs := loadTestRules(t)
	for name, c := range map[string]struct{ hand, seq, want string }{
		"♠ : essai":     {"AKJ72.K5.Q72.J76", "1S 2S", "2NT"},
		"♠ : minimum":   {"Q53.J65.K972.J76", "1S 2S 2NT", "3S"},
		"♠ : décliné":   {"AKJ72.K5.Q72.J76", "1S 2S 2NT 3S", "P"},
		"♠ : maximum":   {"AKJ72.K5.Q72.J76", "1S 2S 2NT 3D", "4S"},
		"♥ : essai":     {"K5.AKJ72.Q72.J76", "1H 2H", "2NT"},
		"♥ : décliné":   {"K5.AKJ72.Q72.J76", "1H 2H 2NT 3H", "P"},
		"♥ : maximum":   {"K5.AKJ72.Q72.J76", "1H 2H 2NT 3C", "4H"},
		"♠ : maximum ♣": {"AKJ72.K5.Q72.J76", "1S 2S 2NT 4C", "4S"},
	} {
		d := mustParsePBN(t, "[Dealer \"N\"]\n[Vulnerable \"None\"]\n[Deal \"N:"+completeDeal(c.hand)+"\"]")
		got := ""
		if r := rs.choose(strings.Fields(c.seq), newFeatures(d.Hands[0]), nil, ""); r != nil {
			got = r.CallText
		}
		if got != c.want {
			t.Errorf("%s : %q, attendu %q", name, got, c.want)
		}
	}
}

// TestAnswersOverDoubledMajor: a doubled 1M gets natural answers, opener and
// responder go on, and the doubler's partner speaks over them.
func TestAnswersOverDoubledMajor(t *testing.T) {
	rs := loadTestRules(t)
	for name, c := range map[string]struct{ hand, seq, want string }{
		"soutien, 3 atouts":             {"Q53.J65.K972.J76", "1S (X)", "2S"},
		"soutien trop faible":           {"953.J65.8762.976", "1S (X)", "P"},
		"4 atouts : barrage":            {"Q953.65.K972.J76", "1S (X)", "3S"},
		"1♠ sur 1♥":                     {"KQ97.5.J972.J762", "1H (X)", "1S"},
		"6 cartes, faible":              {"2.KQ9765.J72.J76", "1S (X)", "2H"},
		"1SA":                           {"72.K65.KJ72.J976", "1S (X)", "1NT"},
		"10 H : surcontre":              {"Q53.K65.KJ72.J76", "1S (X)", "XX"},
		"soutien : manche":              {"AKJ72.K5.AQ72.76", "1S (X) 2S", "4S"},
		"soutien : essai":               {"AKJ72.K5.Q72.J76", "1S (X) 2S", "2NT"},
		"soutien : refus":               {"AKJ72.K5.Q72.J76", "1S (X) 2S 2NT 3S", "P"},
		"couleur 6e : passe":            {"AKJ72.K5.Q72.J76", "1S (X) 2H", "P"},
		"surcontre : manche":            {"Q53.K65.KJ72.K76", "1S (X) XX (2C) P", "4S"},
		"surcontre : punitif":           {"53.K65.KJ72.KJ76", "1S (X) XX (2C) P", "X"},
		"défense sur 2♠ : manche":       {"65.KQ76.A972.K76", "(1S) X (2S)", "4H"},
		"défense sur 2♠ : 8 H":          {"65.KQ76.K972.765", "(1S) X (2S)", "3H"},
		"défense sur 2♠ : faible":       {"65.Q876.9732.765", "(1S) X (2S)", ""},
		"défense sur surcontre":         {"965.Q876.932.765", "(1S) X (XX)", "2H"},
		"défense sur surcontre, sans ♥": {"9652.876.J9732.7", "(1S) X (XX)", "2D"},
	} {
		d := mustParsePBN(t, "[Dealer \"N\"]\n[Vulnerable \"None\"]\n[Deal \"N:"+completeDeal(c.hand)+"\"]")
		got := ""
		if r := rs.choose(strings.Fields(c.seq), newFeatures(d.Hands[0]), nil, ""); r != nil {
			got = r.CallText
		}
		if got != c.want {
			t.Errorf("%s : %q, attendu %q", name, got, c.want)
		}
	}
}

// TestDoubledMinor: after a doubled 1m opener passes a limited answer unless
// strong or short, responder goes on after a redouble, and the doubler's
// partner speaks over them.
func TestDoubledMinor(t *testing.T) {
	rs := loadTestRules(t)
	for name, c := range map[string]struct{ hand, seq, want string }{
		"ouvreur : fit minimum":               {"K5.KQ72.J72.AJ76", "1C (X) 1H", "P"},
		"ouvreur : fit, proposition":          {"K5.KQ72.72.AQ764", "1C (X) 1H", "3H"},
		"ouvreur : fit, manche":               {"A5.KQ72.A7.AKJ76", "1C (X) 1H", "4H"},
		"ouvreur : régulier fort":             {"AQ5.K72.KJ7.AQ96", "1C (X) 1H", "2NT"},
		"ouvreur : corrige en 1♠":             {"KQ75.72.A7.AJ764", "1C (X) 1H", "1S"},
		"ouvreur : corrige en 2♣":             {"72.K5.AQJ72.KJ76", "1D (X) 1S", "2C"},
		"ouvreur : mineure 6e":                {"72.K53.72.AKJ764", "1C (X) 1S", "2C"},
		"répondant : accepte":                 {"Q73.KJ972.Q72.76", "1C (X) 1H 3H", "4H"},
		"surcontre : punitif":                 {"KJ95.K65.72.KJ76", "1D (X) XX (1S) P", "X"},
		"surcontre : majeure 5e":              {"72.KQJ65.K72.K76", "1D (X) XX (1S) P", "2H"},
		"surcontre : fit de ♥":                {"76.A72.AKJ72.Q65", "1D (X) XX (1S) P 2H", "4H"},
		"défense sur 1♥ : 4 H":                {"Q976.Q65.J972.76", "(1C) X (1H)", "1S"},
		"défense sur 1♥ : saut":               {"KQ976.65.K972.76", "(1C) X (1H)", "2S"},
		"défense sur 1♥ : manche":             {"KQ976.65.AK72.76", "(1C) X (1H)", "4S"},
		"défense sur 1♥ : rien":               {"9765.Q65.J972.76", "(1C) X (1H)", ""},
		"défense sur 2♣":                      {"97.KQ65.J9732.76", "(1C) X (2C)", "2H"},
		"défense sur surcontre":               {"9765.65.J9732.76", "(1D) X (XX)", "1S"},
		"défense sur surcontre, sans majeure": {"976.65.J9732.765", "(1C) X (XX)", "1D"},
		"contreur fort : manche":              {"AK85.AK7.KJ72.K5", "(1C) X (1H) 1S", "4S"},
	} {
		d := mustParsePBN(t, "[Dealer \"N\"]\n[Vulnerable \"None\"]\n[Deal \"N:"+completeDeal(c.hand)+"\"]")
		got := ""
		if r := rs.choose(strings.Fields(c.seq), newFeatures(d.Hands[0]), nil, ""); r != nil {
			got = r.CallText
		}
		if got != c.want {
			t.Errorf("%s : %q, attendu %q", name, got, c.want)
		}
	}
}

// TestCompetitionAroundNotrump: responder goes on after his Rubensohl
// transfer, and the partner of a 2M overcall over 1NT can raise.
func TestCompetitionAroundNotrump(t *testing.T) {
	rs := loadTestRules(t)
	for name, c := range map[string]struct{ hand, seq, want string }{
		"Texas ♠ 6e, manche":      {"KQJ765.65.A72.72", "1NT (2H) 3H 3S", "4S"},
		"Texas ♠ 6e, faible":      {"QJ9765.65.972.72", "1NT (2H) 3H 3S", ""},
		"Texas ♠ 5e : 3SA":        {"KQJ76.65.A72.972", "1NT (2H) 3H 3S", "3NT"},
		"l'ouvreur corrige":       {"A95.K65.KQ72.KQ7", "1NT (2H) 3H 3S 3NT", "4S"},
		"l'ouvreur laisse 3SA":    {"A9.KJ65.KQ72.KQ7", "1NT (2H) 3H 3S 3NT", "P"},
		"Texas ♥ sur 2♠":          {"65.KQJ765.A72.72", "1NT (2S) 3D 3H", "4H"},
		"Texas ♣ avec l'arrêt":    {"65.KJ7.Q72.AQ765", "1NT (2H) 2NT 3C", "3NT"},
		"Texas ♣ sans l'arrêt":    {"K65.72.Q72.AQ765", "1NT (2H) 2NT 3C", "3H"},
		"l'ouvreur a l'arrêt":     {"AQ7.KJ5.KJ72.K72", "1NT (2H) 2NT 3C 3H", "3NT"},
		"l'ouvreur sans l'arrêt":  {"AQ75.65.AKJ2.K72", "1NT (2H) 2NT 3C 3H", "4C"},
		"fit sur 2♠ : manche":     {"K72.A65.AKJ72.72", "(1NT) 2S", "4S"},
		"fit sur 2♠ : invitation": {"K7.QJ65.KJ72.872", "(1NT) 2S", "3S"},
		"fit en réveil":           {"K72.A65.AKJ72.72", "(1NT) P 2S", "4S"},
	} {
		d := mustParsePBN(t, "[Dealer \"N\"]\n[Vulnerable \"None\"]\n[Deal \"N:"+completeDeal(c.hand)+"\"]")
		got := ""
		if r := rs.choose(strings.Fields(c.seq), newFeatures(d.Hands[0]), nil, ""); r != nil {
			got = r.CallText
		}
		if got != c.want {
			t.Errorf("%s : %q, attendu %q", name, got, c.want)
		}
	}
}
