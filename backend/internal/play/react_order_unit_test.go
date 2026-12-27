package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// reactRefusal is what the gate of a reaction tells: reason is UNSPECIFIED for a refusal with no detail.
type reactRefusal struct {
	code   connect.Code
	msg    string
	reason playv1.EncounterBlockedReason
}

func wantReactRefusal(t *testing.T, call string, err error, want reactRefusal) {
	t.Helper()
	if want.reason == playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_UNSPECIFIED {
		wantPlainRefusal(t, call, err, want.code, want.msg)
		return
	}
	wantRefusal(t, call, err, want.code, want.msg)
	wantBlockedBy(t, call, err, want.reason)
}

// When two things refuse a reaction at once, the one that is told is the first of: the combat ended, not running, the
// combatant defeated, no reaction of its own, its own turn (only a reaction that no offer made). None of these reads the database.
func TestTheRefusalOfAReactionWhenTwoHold(t *testing.T) {
	t.Parallel()
	refused := func(msg string, reason playv1.EncounterBlockedReason) reactRefusal {
		return reactRefusal{connect.CodeFailedPrecondition, msg, reason}
	}
	ended := refused("the combat has ended", playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ENCOUNTER_ENDED)
	idle := refused("the combat is not running", playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOT_ACTIVE)
	defeated := refused("it is not this combatant's turn", playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOT_YOUR_TURN)
	noOwn := refused("this creature has no reaction", playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_CREATURE_CANNOT_ATTACK)
	ownTurn := reactRefusal{code: connect.CodeInvalidArgument, msg: "on its own turn an attack spends the action, not the reaction"}

	down := playdb.Combatant{Defeated: true}
	cannon := playdb.Combatant{Kind: kindCreature, ActsOnOwnerBonus: true}
	both := playdb.Combatant{Kind: kindCreature, Defeated: true, ActsOnOwnerBonus: true}
	acting := func(c playdb.Combatant) playdb.Combatant {
		c.TurnState = turnActing
		return c
	}
	s := &Service{}
	for name, c := range map[string]struct {
		status string
		who    playdb.Combatant
		want   reactRefusal
		// turnOnly says only the reaction with no offer refuses it before the database.
		turnOnly bool
	}{
		"ended and defeated":          {statusEnded, down, ended, false},
		"ended and no reaction":       {statusEnded, cannon, ended, false},
		"not running and defeated":    {statusSetup, down, idle, false},
		"not running and no reaction": {statusSetup, cannon, idle, false},
		"defeated and no reaction":    {statusActive, both, defeated, false},
		"defeated on its turn":        {statusActive, acting(down), defeated, false},
		"no reaction on its turn":     {statusActive, acting(cannon), noOwn, false},
		"its own turn":                {statusActive, acting(playdb.Combatant{}), ownTurn, true},
	} {
		tx := &combatTx{enc: playdb.Encounter{Status: c.status}}
		wantReactRefusal(t, name, s.mustReactNow(t.Context(), tx, c.who, false), c.want)
		if c.turnOnly {
			continue
		}
		wantReactRefusal(t, name+", offered", s.mustReactNow(t.Context(), tx, c.who, true), c.want)
		wantReactRefusal(t, name+", on any turn", s.mustReactNowOrOnTurn(t.Context(), tx, c.who), c.want)
	}
}
