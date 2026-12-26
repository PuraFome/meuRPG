package autopass

import (
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/PuraFome/meuRPG/backend/internal/rules/reaction"
)

// The vectors of reaction-autopass.spec.ts: the server and the web derive the same key from the window's id and its start.
func TestKeyIsTheWebs(t *testing.T) {
	t.Parallel()
	const id = "0f1e2d3c-4b5a-4987-a6b5-c4d3e2f1a0b9"
	for _, tc := range []struct{ start, want string }{
		{"1970-01-01T00:00:00Z", "f0e1d2c3-b4a5-4678-a94a-3b2c1d0e5f46"},        // a start of 0 changes nothing
		{"2026-12-25T10:00:00.123999Z", "f0e1d2c3-b4a5-4678-a94a-3a8eb1aafe3d"}, // the milliseconds are floored
		{"2026-12-25T10:00:30.124Z", "f0e1d2c3-b4a5-4678-a94a-3a8eb1ab49ea"},
	} {
		start, err := time.Parse(time.RFC3339Nano, tc.start)
		if err != nil {
			t.Fatal(err)
		}
		if got := Key(id, start); got != tc.want {
			t.Errorf("Key at %s = %s, want %s", tc.start, got, tc.want)
		}
		if got := Key("0F1E2D3C-4B5A-4987-A6B5-C4D3E2F1A0B9", start); got != tc.want {
			t.Errorf("Key of the upper case at %s = %s, want %s", tc.start, got, tc.want)
		}
		if !Is(id, tc.want, start) || Is(id, id, start) || Is(id, "", start) || Is(id, tc.want, start.Add(time.Second)) {
			t.Errorf("Is at %s does not tell the auto-pass key of this start from another", tc.start)
		}
	}
}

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
