package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The questions of an attack that keep waiting, and the roads on which the master alone moves the fight on (RN-31).

// A roller under a condition keeps the master able to pass the turn; once the condition is taken off, the next round's roll is
// accepted.
func TestAStunnedRollerDoesNotHoldTheMasterOrTheNextRound(t *testing.T) {
	t.Parallel()
	for _, k := range askRolls {
		t.Run(k.name, func(t *testing.T) {
			t.Parallel()
			f := newTargetFight(t)
			id := f.askAttack(t, "Goblin", k)
			if _, err := f.conditions(t, f.master, f.e, "Toren", []string{"condition:stunned"}, true, false); err != nil {
				t.Fatalf("SetCombatantConditions(stunned) error = %v", err)
			}
			wantMasterPassesTheTurn(t, f.armed, f.e)
			wantEndedOnce(t, f.favorParty, id, true)
			if _, err := f.conditions(t, f.master, f.e, "Toren", []string{}, true, false); err != nil {
				t.Fatalf("SetCombatantConditions(none) error = %v", err)
			}
			f.e = f.passTo(t, f.e, "Toren")
			f.wantAttacksAnother(t, "Goblin", id)
		})
	}
}

// targetChange changes the Goblin, the target of a question, and leaves it in the fight.
type targetChange struct {
	name   string
	change func(t *testing.T, f *favorFight)
}

var targetChanges = []targetChange{
	{"changes side", func(t *testing.T, f *favorFight) {
		t.Helper()
		if _, err := f.master.combat.SetCombatantSide(t.Context(), connect.NewRequest(&playv1.SetCombatantSideRequest{
			CampaignId: f.campaignID, EncounterId: f.e.GetId(), CombatantId: f.id(t, "Goblin"), IdempotencyKey: newKey(),
			Side: playv1.CombatantSide_COMBATANT_SIDE_PARTY,
		})); err != nil {
			t.Fatalf("SetCombatantSide(Goblin, party) error = %v", err)
		}
	}},
	{"moves out of reach", func(t *testing.T, f *favorFight) {
		t.Helper()
		if _, err := f.master.combat.MoveCombatant(t.Context(), connect.NewRequest(&playv1.MoveCombatantRequest{
			CampaignId: f.campaignID, EncounterId: f.e.GetId(), CombatantId: f.id(t, "Goblin"), IdempotencyKey: newKey(), Col: 10, Row: 8,
		})); err != nil {
			t.Fatalf("MoveCombatant(Goblin) error = %v", err)
		}
	}},
	{"is hidden", func(t *testing.T, f *favorFight) {
		t.Helper()
		f.hideGoblin(t, true)
	}},
}

func TestAnAttackQuestionStaysWhenItsTargetOnlyChanges(t *testing.T) {
	t.Parallel()
	for _, k := range askRolls {
		for _, c := range targetChanges {
			t.Run(k.name+", the target "+c.name, func(t *testing.T) {
				t.Parallel()
				f := newTargetFight(t)
				id := f.askAttack(t, "Goblin", k)
				c.change(t, f)
				if !f.holdExists(t, id) || f.favorHolds(t) {
					t.Fatalf("hold there %v, Inspiration back %v; want the question kept", f.holdExists(t, id), f.favorHolds(t))
				}
				wantMasterPassesTheTurn(t, f.armed, f.e)
				wantEndedOnce(t, f.favorParty, id, true)
			})
		}
	}
}

func TestTheEndOfTheGameSessionLeavesNoQuestionOfTheCombatOpen(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		ask  func(t *testing.T, f *favorFight) string
	}{
		{"Lucky", func(t *testing.T, f *favorFight) string { t.Helper(); return f.spentOnLucky(t) }},
		{"a Bardic die", func(t *testing.T, f *favorFight) string { t.Helper(); return f.spentOnDie(t) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newHalflingFavorFight(t)
			id := tc.ask(t, f)
			f.endSession(t)
			if n := openHolds(t, f.armed, "campaign_id", f.campaignID); n != 0 {
				t.Errorf("%d questions are open after the session ended, want none", n)
			}
			wantQuestionOver(t, f.favorParty, id, true)
		})
	}
}
