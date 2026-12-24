package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// What a revision does with a rider row of a kind it does not know, as a rolled back one does with "reminder"
// (migration 00391): it reads it as a Stunning Strike offer, refuses every choice on it, and lets it be declined.
// The row goes with its round.
func TestARiderKindTheRevisionDoesNotKnow(t *testing.T) {
	t.Parallel()
	const unknown = "from-a-newer-revision"
	if got := riderKindProto(unknown); got != playv1.HitRiderKind_HIT_RIDER_KIND_STUNNING_STRIKE {
		t.Errorf("riderKindProto = %v, want the Stunning Strike", got)
	}
	for _, choice := range []playv1.HitRiderChoice{playv1.HitRiderChoice_HIT_RIDER_CHOICE_STUN, playv1.HitRiderChoice_HIT_RIDER_CHOICE_APPLY} {
		if _, err := riderChoiceOf(unknown, choice); err == nil {
			t.Errorf("riderChoiceOf(%v) accepted", choice)
		}
	}
	if got, err := riderChoiceOf(unknown, playv1.HitRiderChoice_HIT_RIDER_CHOICE_DECLINE); err != nil || got != choiceDecline {
		t.Errorf("declining = %q, %v", got, err)
	}
}
