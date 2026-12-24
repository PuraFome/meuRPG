package riders

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

func TestMayReadAndAnswer(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{OpenHand, Stunning, Creature, Reminder, Feature} {
		if !May(kind, true, false) {
			t.Errorf("%s: the master may", kind)
		}
		if May(kind, false, false) {
			t.Errorf("%s: another player may not", kind)
		}
		if got, want := May(kind, false, true), kind != Creature && kind != Reminder; got != want {
			t.Errorf("%s: the attacker's player = %v, want %v", kind, got, want)
		}
	}
}

func TestFeatureChoice(t *testing.T) {
	t.Parallel()
	push, pull := playv1.HitRiderChoice_HIT_RIDER_CHOICE_PUSH, playv1.HitRiderChoice_HIT_RIDER_CHOICE_PULL
	if c, ok := FeatureChoice(Pull, pull); !ok || c != Pull {
		t.Errorf("pull of a pull = %q %v", c, ok)
	}
	if _, ok := FeatureChoice(Pull, push); ok {
		t.Error("a pull takes no push")
	}
	if c, ok := FeatureChoice(Push, playv1.HitRiderChoice_HIT_RIDER_CHOICE_DECLINE); !ok || c != Decline {
		t.Errorf("decline = %q %v", c, ok)
	}
}

func TestDistance(t *testing.T) {
	t.Parallel()
	ft := func(n int32) *int32 { return &n }
	for _, tc := range []struct {
		asked *int32
		want  int
		ok    bool
	}{{nil, 15, true}, {ft(5), 5, true}, {ft(15), 15, true}, {ft(0), 0, false}, {ft(7), 0, false}, {ft(20), 0, false}, {ft(-5), 0, false}} {
		if got, ok := Distance(15, tc.asked); got != tc.want || ok != tc.ok {
			t.Errorf("Distance(15, %v) = %d %v, want %d %v", tc.asked, got, ok, tc.want, tc.ok)
		}
	}
}

func TestOpens(t *testing.T) {
	t.Parallel()
	good := Hit{Player: true, Seen: true}
	if !Opens(good) {
		t.Fatal("a player's hit on a creature they see opens")
	}
	if !Opens(Hit{}) {
		t.Error("an NPC's hit opens: the master sees the target")
	}
	for name, edit := range map[string]func(*Hit){
		"own side":      func(h *Hit) { h.SameSide = true },
		"downed target": func(h *Hit) { h.Down = true },
		"unseen target": func(h *Hit) { h.Seen = false },
	} {
		h := good
		edit(&h)
		if Opens(h) {
			t.Errorf("%s: opens", name)
		}
	}
}

// Once a turn is spent by an applied offer, not by a refusal; hits are numbered by the damage that opened them.
func TestSpentAndHitNumber(t *testing.T) {
	t.Parallel()
	row := func(pending, turn, choice string) Row {
		return Row{Attacker: "a", Target: "t", Key: "feature:x", Turn: turn, Pending: pending, Used: choice != "", Choice: choice}
	}
	if Spent([]Row{row("1", "1:a", Decline), row("2", "1:b", Push)}, "a", "feature:x", "1:a") {
		t.Error("a refusal, or another turn's push, spends nothing")
	}
	if !Spent([]Row{row("1", "1:a", Pull)}, "a", "feature:x", "1:a") {
		t.Error("an applied pull spends")
	}
	rows := []Row{row("1", "1:a", Push), row("2", "1:a", "")}
	if got := HitNumber(rows, rows[1]); got != 2 {
		t.Errorf("HitNumber = %d, want 2", got)
	}
}

func TestLogProtoOfAPull(t *testing.T) {
	t.Parallel()
	out := LogProto(Line{Choice: Pull, Result: Applied, PushedFt: 10, SourceName: "Laço"}, false, false)
	if out.GetChoice() != playv1.HitRiderChoice_HIT_RIDER_CHOICE_PULL || !out.GetPulled() || out.GetSourceNamePt() != "Laço" || out.GetPushedFt() != 10 {
		t.Errorf("line = %v", out)
	}
}
