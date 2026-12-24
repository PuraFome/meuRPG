package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// A reminder stays when its attacker falls, until it is closed or its round ends (#1637): the text still holds, as
// the Strength a shadow drained before a Hellish Rebuke felled it. The card and the monk's offer are dropped.
func TestAReminderStaysWhenItsAttackerFalls(t *testing.T) {
	t.Parallel()
	d := &encounterData{
		enc: playdb.Encounter{Round: 1},
		cs:  []playdb.Combatant{{ID: "shadow", Kind: kindNPC, Defeated: true}, {ID: "hero", Kind: kindPlayer}},
		riders: []playdb.HitRider{
			{ID: "reminder", Kind: riderReminder, Round: 1, AttackerID: "shadow", TargetID: "hero"},
			{ID: "card", Kind: riderCreature, Round: 1, AttackerID: "shadow", TargetID: "hero"},
			{ID: "stun", Kind: riderStunning, Round: 1, AttackerID: "shadow", TargetID: "hero"},
		},
	}
	var got []string
	for _, o := range d.hitRidersView(combatViewer{master: true}, nil) {
		got = append(got, o.GetId())
		if o.GetKind() != playv1.HitRiderKind_HIT_RIDER_KIND_REMINDER {
			t.Errorf("%s is offered for a fallen attacker", o.GetId())
		}
	}
	if !slices.Equal(got, []string{"reminder"}) {
		t.Errorf("offers = %v, want the reminder alone", got)
	}
}
