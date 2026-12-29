package engine

import (
	"strings"
	"testing"
)

// TestLimitedHandsStopBelowSlam: hands whose strength is already known do not
// restart towards a slam.
func TestLimitedHandsStopBelowSlam(t *testing.T) {
	loadTestRules(t)
	for name, c := range map[string]struct{ deal, end string }{
		// Drury: partner passed first, two clubs to lose at 6♠.
		"Drury": {`[Dealer "N"]
[Vulnerable "EW"]
[Deal "N:Q86.A7.KJ93.T742 92.J86.74.KQJ985 AKJ74.KQ5.A82.63 T53.T9432.QT65.A"]`, " S:3SA W:Passe N:4P E:Passe S:Passe W:Passe"},
		// 2♣ – 2♦ – 2NT shows 22-23: 22 is the minimum, an ace is missing.
		"2SA 22-23": {`[Dealer "S"]
[Vulnerable "EW"]
[Deal "S:KQ5.AK7.AQJ4.QJ6 4.T98432.T93.AT8 AJ7.QJ5.K62.K973 T98632.6.875.542"]`, " N:5SA E:Passe S:6SA W:Passe N:Passe E:Passe"},
	} {
		got := formatAuction(NewEngine(mustParsePBN(t, c.deal)).Run())
		if !strings.HasSuffix(got, c.end) {
			t.Errorf("%s : enchères\n %s\nfin attendue\n %s", name, got, c.end)
		}
	}
}
