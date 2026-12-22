// Package deathsave holds what the play module knows about a death saving throw that needs no store,
// no transport and no Service (RN-03): the outcomes as an event keeps them and as the API spells them,
// and what a d20 does to the save. The counts are package combat's.
package deathsave

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// The faces that decide by themselves (SRD 5.1, "Death Saving Throws").
const (
	naturalOne    = 1
	naturalTwenty = 20
)

// The death save outcomes as an event keeps them.
const (
	Success  = "success"
	Failure  = "failure"
	Critical = "critical_failure"
	Revived  = "revived"
)

// ToProto is each outcome as the API spells it.
var ToProto = map[string]playv1.DeathSaveOutcome{
	Success:  playv1.DeathSaveOutcome_DEATH_SAVE_OUTCOME_SUCCESS,
	Failure:  playv1.DeathSaveOutcome_DEATH_SAVE_OUTCOME_FAILURE,
	Critical: playv1.DeathSaveOutcome_DEATH_SAVE_OUTCOME_CRITICAL_FAILURE,
	Revived:  playv1.DeathSaveOutcome_DEATH_SAVE_OUTCOME_REVIVED,
}

// OutcomeOf names what a d20 does to a death save.
func OutcomeOf(face, bonus int) string {
	switch {
	case face == naturalTwenty:
		return Revived
	case face == naturalOne:
		return Critical
	case face+bonus >= combat.DeathSaveDC:
		return Success
	}
	return Failure
}

// Failed says the outcome of a death save is a failure the hook answers (a natural 1 included).
func Failed(outcome string) bool {
	return outcome == Failure || outcome == Critical
}
