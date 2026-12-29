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
