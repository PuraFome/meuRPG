package heldmsg

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The statuses a window can have are the ones the database allows: every one but "open" closes a window, and each is decided in
// ForgetsOn, so a status added by a later migration fails here until it is.
func TestEveryStatusAWindowClosesWithIsDecided(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("../../../migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("migrations = %d files, %v", len(files), err)
	}
	check := regexp.MustCompile(`reaction_windows_status_valid CHECK \(status IN \(([^)]*)\)`)
	var list string
	for _, f := range files { // in order: the last definition is the one in force
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		if m := check.FindAllSubmatch(body, -1); m != nil {
			list = string(m[0][1])
		}
	}
	statuses := regexp.MustCompile(`'([a-z_]+)'`).FindAllStringSubmatch(list, -1)
	if len(statuses) < 3 {
		t.Fatalf("statuses of a window = %q, want at least open, answered and closed", list)
	}
	for _, s := range statuses {
		if _, decided := ForgetsOn(s[1]); s[1] != "open" && !decided {
			t.Errorf("status %q: ForgetsOn does not say whether its window's question goes", s[1])
		}
	}
}

func TestNamesIsTheWindowTheKeptRequestAnswers(t *testing.T) {
	t.Parallel()
	respond, err := anypb.New(&playv1.RespondContestRequest{ContestId: "c"})
	if err != nil {
		t.Fatalf("anypb.New() error = %v", err)
	}
	start, err := anypb.New(&playv1.StartContestRequest{})
	if err != nil {
		t.Fatalf("anypb.New() error = %v", err)
	}
	cases := []struct {
		name, kind, contest string
		request             proto.Message
		want                bool
	}{
		{"a concentration save", "concentration_save", "", &playv1.ResolveConcentrationSaveRequest{WindowId: "w"}, true},
		{"an effect's save", "effect_save", "", &playv1.RollEffectSaveRequest{WindowId: "w"}, true},
		{"a rider's mount save", "mount_save", "", &playv1.RollMountSaveRequest{RiderId: "r"}, true},
		{"another rider's", "mount_save", "", &playv1.RollMountSaveRequest{RiderId: "x"}, false},
		{"another window of the kind", "effect_save", "", &playv1.RollEffectSaveRequest{WindowId: "x"}, false},
		{"a Counterspell", "counterspell_check", "", &playv1.AnswerReactionRequest{WindowId: "w"}, true},
		{"a concentration save, the id in upper case", "concentration_save", "", &playv1.ResolveConcentrationSaveRequest{WindowId: "W"}, true},
		{"an effect's save, the id in upper case", "effect_save", "", &playv1.RollEffectSaveRequest{WindowId: "W"}, true},
		{"a Counterspell, the id in upper case", "counterspell_check", "", &playv1.AnswerReactionRequest{WindowId: "W"}, true},
		{"a throw back, the id in upper case", "weapon_attack", "", &playv1.RollAttackRequest{CatchWindowId: "W"}, true},
		{"a rider's mount save, the id in upper case", "mount_save", "", &playv1.RollMountSaveRequest{RiderId: "R"}, true},
		{"the defender's answer, the id in upper case", "contest_check", "C", respond, true},
		{"a throw back", "weapon_attack", "", &playv1.RollAttackRequest{CatchWindowId: "w"}, true},
		{"an attack of its own", "weapon_attack", "", &playv1.RollAttackRequest{}, false},
		{"the defender's answer", "contest_check", "c", respond, true},
		{"another contest", "contest_check", "d", respond, false},
		{"the initiator's roll", "contest_check", "c", start, false},
		{"a window of no contest", "contest_check", "", respond, false},
		{"a roll no window asks for", "scene_check", "", &playv1.RollEffectSaveRequest{WindowId: "w"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b, err := proto.Marshal(tc.request)
			if err != nil {
				t.Fatalf("Marshal() error = %v", err)
			}
			if got := Names(tc.kind, b, Window{ID: "w", Kind: "mount_save", Reactor: "r", Contest: tc.contest}); got != tc.want {
				t.Errorf("Names() = %v, want %v", got, tc.want)
			}
			if Names("mount_save", b, Window{ID: "w", Kind: "effect_save", Reactor: "r"}) {
				t.Error("a rider's save is named by a window that is not a mount save")
			}
			if Names(tc.kind, []byte{0xff}, Window{ID: "w", Kind: "mount_save", Reactor: "r", Contest: tc.contest}) {
				t.Error("Names(unreadable) = true, want false")
			}
		})
	}
}
