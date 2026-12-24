package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/riders"
)

// What a revision does with a rider row of a kind it does not know, as a rolled back one does with "reminder"
// (migration 00391): it reads it as a Stunning Strike offer, refuses every choice on it, and lets it be declined.
// The row goes with its round. Declining it there writes the line of any rider, secret only when a side is hidden: for
// a creature the players see, they read it, the log hint included. Nothing in the new code can stop that.
func TestARiderKindTheRevisionDoesNotKnow(t *testing.T) {
	t.Parallel()
	const unknown = "from-a-newer-revision"
	if got := riders.KindProto(unknown); got != playv1.HitRiderKind_HIT_RIDER_KIND_STUNNING_STRIKE {
		t.Errorf("KindProto = %v, want the Stunning Strike", got)
	}
	for _, choice := range []playv1.HitRiderChoice{playv1.HitRiderChoice_HIT_RIDER_CHOICE_STUN, playv1.HitRiderChoice_HIT_RIDER_CHOICE_APPLY} {
		if _, ok := riders.ChoiceOf(unknown, choice); ok {
			t.Errorf("ChoiceOf(%v) accepted", choice)
		}
	}
	if got, ok := riders.ChoiceOf(unknown, playv1.HitRiderChoice_HIT_RIDER_CHOICE_DECLINE); !ok || got != choiceDecline {
		t.Errorf("declining = %q, %v", got, ok)
	}
	if secretOf(playdb.Combatant{Kind: kindNPC}, playdb.Combatant{Kind: kindPlayer}) {
		t.Error("the line of a rider between two creatures the players see is secret")
	}
}

// And who reads such a row: the master, and the player who plays the attacker, one of its creatures' too, as a Stunning
// Strike offer with the action's key and the button to decline it. The rider the revision knows as a creature's is the
// master's alone, so this is what a rolled back revision shows of the reminder of a player's creature.
func TestARiderKindTheRevisionDoesNotKnowIsReadByTheAttackersPlayer(t *testing.T) {
	t.Parallel()
	const unknown, owner, action = "from-a-newer-revision", "user-1", "monster:giant-spider#web"
	d := &encounterData{
		enc: playdb.Encounter{Round: 1},
		cs:  []playdb.Combatant{{ID: "spider", Kind: kindCreature, UserID: new(owner)}, {ID: "goblin", Kind: kindNPC}},
		riders: []playdb.HitRider{
			{ID: "row", Kind: unknown, Round: 1, AttackerID: "spider", TargetID: "goblin", ActionKey: new(action)},
		},
	}
	for name, v := range map[string]combatViewer{"the master": {master: true}, "the attacker's player": {userID: owner}} {
		got := d.hitRidersView(v, nil)
		if len(got) != 1 || got[0].GetKind() != playv1.HitRiderKind_HIT_RIDER_KIND_STUNNING_STRIKE || got[0].GetActionKey() != action {
			t.Errorf("%s reads %v, want a Stunning Strike with the action", name, got)
		}
	}
	if got := d.hitRidersView(combatViewer{userID: "user-2"}, nil); len(got) != 0 {
		t.Errorf("another player reads %v", got)
	}
}
