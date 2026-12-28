// Package autopass says which reaction windows pass by themselves and since when they wait (RN-31), and times that wait (Due,
// PassDue).
package autopass

import (
	"time"

	"github.com/PuraFome/meuRPG/backend/internal/rules/reaction"
)

// Opportunity is the kind of an opportunity-attack offer, which is not a row of reaction_windows.
const Opportunity reaction.Kind = "opportunity"

// passes are the reactions a player may leave unanswered, so that not answering is "Deixar passar", the opportunity attack
// among them: never a saving throw, a contest or the master's check. This table alone says it: the web reads the start.
var passes = map[reaction.Kind]bool{
	reaction.Shield: true, reaction.UncannyDodgeKind: true, reaction.HellishRebukeKind: true, reaction.CounterspellKind: true,
	reaction.CuttingWords: true, reaction.DeflectKind: true, reaction.ManeuverReduceKind: true, reaction.ProtectionKind: true,
	reaction.FeatherFall: true, reaction.SlowFall: true, reaction.Readied: true, reaction.Feature: true, Opportunity: true,
}

// Facts is what decides whether an open window passes by itself.
type Facts struct {
	Kind reaction.Kind
	// Turn: its turn to be answered has come and its action waits for nothing else. Player: the reactor is a player's character,
	// or, for an opportunity offer alone, a player's creature.
	Turn, Player, SecondStep, Hidden, Quiet bool
}

// Opened is when the wait of a window that passes by itself began (at, when its turn came), nil for one that does not.
func (f Facts) Opened(at time.Time) *time.Time {
	if !passes[f.Kind] || !f.Turn || !f.Player || f.SecondStep || f.Hidden || f.Quiet {
		return nil
	}
	return &at
}
