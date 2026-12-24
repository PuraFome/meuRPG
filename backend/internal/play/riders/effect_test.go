package riders

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

// A rider with no forced move leaves a lasting effect (#869): its offer takes APPLY, never a move.
func TestAnEffectRidersOfferTakesApply(t *testing.T) {
	t.Parallel()
	r := link.HitRider{Source: "feature:x@mesa", EffectKey: "opaque-effect-key", Frequency: "once_per_turn"}
	apply, push := playv1.HitRiderChoice_HIT_RIDER_CHOICE_APPLY, playv1.HitRiderChoice_HIT_RIDER_CHOICE_PUSH
	if got := Offer("o", Row{}, r, nil); got.GetChoice() != apply || got.GetMaxFt() != 0 {
		t.Errorf("offer = %v, want APPLY with no distance", got)
	}
	ft := int32(5)
	for name, tc := range map[string]struct {
		choice playv1.HitRiderChoice
		ft     *int32
		ok     bool
	}{
		"apply":           {apply, nil, true},
		"apply with feet": {apply, &ft, false},
		"push":            {push, nil, false},
		"unset":           {playv1.HitRiderChoice_HIT_RIDER_CHOICE_UNSPECIFIED, nil, false},
		"decline":         {playv1.HitRiderChoice_HIT_RIDER_CHOICE_DECLINE, nil, true},
	} {
		if _, ok := CallOf(r, tc.choice, tc.ft); ok != tc.ok {
			t.Errorf("%s: taken = %v, want %v", name, ok, tc.ok)
		}
	}
	if _, ok := CallOf(link.HitRider{ForcedMove: Push, ForcedMoveFt: 10}, apply, nil); ok {
		t.Error("a push takes no APPLY")
	}
}

// A rider that neither moves nor leaves an effect opens no offer, and an applied effect spends the turn.
func TestOfferedAndSpentByAnEffect(t *testing.T) {
	t.Parallel()
	empty := link.HitRider{Source: "feature:x@mesa", Frequency: "once_per_turn"}
	if got := Offered([]link.HitRider{empty}, link.Attack{}, nil, "a", "1:a"); len(got) != 0 {
		t.Errorf("offered = %v, want none", got)
	}
	rows := []Row{{Attacker: "a", Key: "feature:x@mesa", Turn: "1:a", Choice: Apply, Used: true}}
	if !Spent(rows, "a", "feature:x@mesa", "1:a") {
		t.Error("an applied effect does not spend the turn")
	}
}
