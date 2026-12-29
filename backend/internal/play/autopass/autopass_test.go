package autopass

import (
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/PuraFome/meuRPG/backend/internal/rules/reaction"
)

// Every kind of window, by name: whether one that waits for its player passes by itself. A new kind has to choose.
var passesByKind = map[reaction.Kind]bool{
	"shield": true, "uncanny_dodge": true, "hellish_rebuke": true, "counterspell": true, "cutting_words": true,
	"deflect_missiles": true, "maneuver_reduce": true, "protection": true, "feather_fall": true, "slow_fall": true,
	"readied": true, "feature": true, "opportunity": true,
	"concentration_save": false, "effect_save": false, "mount_save": false, "contest": false, "master_check": false,
	"legendary_resistance": false, "parry": false, "dismount": false,
}

func TestWhichKindsPassByThemselves(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../rules/reaction/reaction.go")
	if err != nil {
		t.Fatal(err)
	}
	declared := regexp.MustCompile(`(?m)^\s*\w+\s+Kind = "(\w+)"`).FindAllStringSubmatch(string(raw), -1)
	if len(declared) != len(passesByKind)-1 { // the offer is not a kind of rules/reaction
		t.Errorf("rules/reaction declares %d kinds, the table has %d", len(declared), len(passesByKind)-1)
	}
	for _, m := range declared {
		if _, ok := passesByKind[reaction.Kind(m[1])]; !ok {
			t.Errorf("the kind %s is not in the table: say whether its window passes by itself", m[1])
		}
	}
	at := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	for kind, passes := range passesByKind {
		got := Facts{Kind: kind, Turn: true, Player: true}.Opened(at)
		if (got != nil) != passes || got != nil && !got.Equal(at) {
			t.Errorf("%s: opened = %v, want passes %v", kind, got, passes)
		}
	}
}

// What never passes, whatever its kind: a window not asked yet or whose action waits, an NPC's, a second step, a hidden
// creature's and a quiet one.
func TestWhatNeverPassesByItself(t *testing.T) {
	t.Parallel()
	ok := Facts{Kind: reaction.HellishRebukeKind, Turn: true, Player: true}
	at := time.Unix(1, 0)
	for name, change := range map[string]func(*Facts){
		"its turn has not come":  func(f *Facts) { f.Turn = false },
		"an NPC's window":        func(f *Facts) { f.Player = false },
		"the second step":        func(f *Facts) { f.SecondStep = true },
		"a hidden creature's":    func(f *Facts) { f.Hidden = true },
		"a window that is quiet": func(f *Facts) { f.Quiet = true },
	} {
		f := ok
		change(&f)
		if got := f.Opened(at); got != nil {
			t.Errorf("%s: opened = %v, want none", name, got)
		}
	}
}
