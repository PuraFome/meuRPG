package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// preyLabel is the creature of a character that a monster hits in these tests. They need the database
// (MEURPG_TEST_DATABASE_URL).
const preyLabel = "Presa"

// preyFight is a fight with no map in which the monster is on turn and Brisa has a creature of the key, "Presa".
func preyFight(t *testing.T, prey, monster string) (*armed, *playv1.Encounter, string) {
	t.Helper()
	a := newCastingParty(t)
	a.give(t, a.bri, prey, preyLabel)
	return creatureFightOf(t, a, true, monster, false)
}

// bitePrey has the monster hit "Presa" with the attack and lands the damage.
func (a *armed) bitePrey(t *testing.T, e *playv1.Encounter, monster, attack string) {
	t.Helper()
	a.land(t, e, a.hitFor(t, a.master, e, monster, attack, preyLabel).GetId())
}

// A card whose attack says more reaches a creature as it does a character: the card, and no reminder (#1637).
func TestCreatureTarget_ACardWithMoreTextComesAlone(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ monster, action string }{
		"a wight's Life Drain": {"monster:wight", "monster:wight#life-drain"},
		"a giant spider's":     {"monster:giant-spider", "monster:giant-spider#bite"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, monster := preyFight(t, wolfCreature, tc.monster)
			res := a.mustAttack(t, a.master, e, monster, "basic:0", preyLabel, d20(19))
			wantHit(t, name, res, hit)
			a.mustDamage(t, a.master, e, res.GetPendingDamage().GetId(), typedDamage(3))
			cards := a.creatureOffers(t)
			if len(cards) != 1 || cards[0].GetActionKey() != tc.action || cards[0].GetText() == "" {
				t.Fatalf("cards = %v, want one of %s with its text", cards, tc.action)
			}
			if got := a.reminders(t); len(got) != 0 {
				t.Errorf("reminders = %v, want none beside the card", got)
			}
		})
	}
}
