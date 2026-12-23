package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// When the first turn of one that rolled in a running fight comes (#1625). These tests need the database.

// wantFirstTurn fails unless each of who reads want for the combatant.
func (a *armed) wantFirstTurn(t *testing.T, label string, want playv1.FirstTurn, who ...*user) {
	t.Helper()
	for _, u := range who {
		if got := byLabel(t, a.get(t, u), label).GetFirstTurn(); got != want {
			t.Errorf("first_turn of %s = %v, want %v", label, got, want)
		}
	}
}

const (
	noFirstTurn   = playv1.FirstTurn_FIRST_TURN_UNSPECIFIED
	firstThisTurn = playv1.FirstTurn_FIRST_TURN_THIS_ROUND
	firstNextTurn = playv1.FirstTurn_FIRST_TURN_NEXT_ROUND
)

func TestLateJoinFirstTurnOfAHighRollIsThisRoundUntilItBegins(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.lateParty(t)
	a.mustJoinLate(t, e, a.bri)
	a.wantFirstTurn(t, "Brisa", noFirstTurn, a.master, a.bia)
	res, err := a.submitInitiative(t, a.bia, a.get(t, a.master), "Brisa", 10) // 13, after Toren
	if err != nil {
		t.Fatalf("SubmitInitiative() error = %v", err)
	}
	for _, c := range res.GetEncounter().GetCombatants() {
		if c.GetLabel() == "Brisa" && c.GetFirstTurn() != firstThisTurn {
			t.Errorf("the roll's answer says %v, want this round", c.GetFirstTurn())
		}
	}
	a.wantFirstTurn(t, "Brisa", firstThisTurn, a.master, a.bia)
	a.wantFirstTurn(t, "Brisa", noFirstTurn, a.caio)
	a.wantFirstTurn(t, "Toren", noFirstTurn, a.master, a.caio)
	a.pass(t)
	a.wantOnTurn(t, "her first turn", 1, "Brisa")
	a.wantFirstTurn(t, "Brisa", noFirstTurn, a.master, a.bia)
	a.passThrough(t, 1, "Pensantus", "Goblin", "Toren")
	a.wantFirstTurn(t, "Brisa", noFirstTurn, a.master, a.bia)
}

func TestLateJoinFirstTurnOfALowRollIsNextRoundAndThenThisOne(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.lateParty(t)
	a.pass(t)
	a.wantOnTurn(t, "Pensantus's turn", 1, "Pensantus")
	a.mustJoinLate(t, e, a.bri)
	a.lateRoll(t, a.master, "Brisa", 10) // 13, its place passed
	a.wantFirstTurn(t, "Brisa", firstNextTurn, a.master, a.bia)
	a.pass(t)
	a.wantFirstTurn(t, "Brisa", firstNextTurn, a.master, a.bia)
	a.pass(t)
	a.wantOnTurn(t, "round 2", 2, "Toren")
	a.wantFirstTurn(t, "Brisa", firstThisTurn, a.master, a.bia)
	a.pass(t)
	a.wantOnTurn(t, "her first turn", 2, "Brisa")
	a.wantFirstTurn(t, "Brisa", noFirstTurn, a.master, a.bia)
	a.passThrough(t, 2, "Pensantus", "Goblin", "Toren")
	a.wantFirstTurn(t, "Brisa", noFirstTurn, a.master, a.bia)
}

func TestLateJoinFirstTurnInAJointTurn(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.lateParty(t)
	a.mustJoinLate(t, e, a.bri)
	a.lateRoll(t, a.bia, "Brisa", 17) // 20, as Toren, who is on turn
	a.wantFirstTurn(t, "Brisa", firstNextTurn, a.master, a.bia)
	a.passThrough(t, 1, "Pensantus", "Goblin")
	a.pass(t)
	a.wantOnTurn(t, "the next round", 2, "Brisa,Toren")
	a.wantFirstTurn(t, "Brisa", noFirstTurn, a.master, a.bia)
	a.mustEndPart(t, a.master, a.get(t, a.master), "Brisa")
	a.wantFirstTurn(t, "Brisa", noFirstTurn, a.master, a.bia)
}

func TestLateJoinFirstTurnGoesWithTheUndoOfTheRoll(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.lateParty(t)
	a.mustJoinLate(t, e, a.bri)
	a.lateRoll(t, a.bia, "Brisa", 10)
	a.wantFirstTurn(t, "Brisa", firstThisTurn, a.master, a.bia)
	a.wantUndoable(t, "the roll")
	a.wantFirstTurn(t, "Brisa", noFirstTurn, a.master, a.bia)
	a.pass(t)
	a.lateRoll(t, a.bia, "Brisa", 10) // 13, its place passed now
	a.wantFirstTurn(t, "Brisa", firstNextTurn, a.master, a.bia)
}

func TestLateJoinARollThatStartsTheTurnHasNoFirstTurnToSay(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.lateParty(t)
	a.mustJoinLate(t, e, a.bri)
	a.execSQL(t, `UPDATE combatants SET defeated = true WHERE id <> $1`, a.id(t, "Brisa"))
	a.lateRoll(t, a.bia, "Brisa", 10)
	a.wantOnTurn(t, "her roll started the turn", 1, "Brisa")
	a.wantFirstTurn(t, "Brisa", noFirstTurn, a.master, a.bia)
}

func TestLateJoinACharacterAlreadyInTheFightAddsNothing(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.lateParty(t)
	want := labels(a.get(t, a.master))
	for name, ids := range map[string][]*charactersv1.Character{
		"with a goblin":         {a.goblin, a.toren},
		"with another new hero": {a.bri, a.toren},
	} {
		req := &playv1.AddCombatantsRequest{CampaignId: a.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey()}
		for _, c := range ids {
			req.Participants = append(req.Participants, &playv1.Participant{CharacterId: c.GetId()})
		}
		_, err := a.master.combat.AddCombatants(t.Context(), connect.NewRequest(req))
		wantCode(t, name, err, connect.CodeFailedPrecondition)
		wantEncounterBlocked(t, err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_CHARACTER_ALREADY_IN_FIGHT)
	}
	if got := labels(a.get(t, a.master)); len(got) != len(want) {
		t.Errorf("combatants = %v after the refusals, want %v", got, want)
	}
}
