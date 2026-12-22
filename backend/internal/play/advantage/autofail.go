package advantage

import "github.com/PuraFome/meuRPG/backend/internal/rules/combat"

// Failure is why a saving throw fails with no die (SRD 5.1, Conditions): the zero value is no
// failure. A roll keeps it, so every later read follows the same rule about what a player may read.
type Failure struct {
	Reason string `json:"reason"`
	// Hidden says the only conditions behind the failure come from effects the master hides (RN-10).
	Hidden bool `json:"hidden,omitempty"`
}

// failingConditions are the conditions that fail a saving throw, in the order one is named when a
// creature has more than one.
var failingConditions = []string{"condition:paralyzed", "condition:petrified", "condition:stunned", "condition:unconscious"}

// AutoFail says whether and why the creature fails a save of the ability with no die
// (combat.AutoFailsSave decides it; an ability check never fails this way). down says it is at 0 hit points, which is the reason then,
// "A 0 pontos de vida"; otherwise the reason is the first condition a player may read, else the first one, hidden.
// names are the conditions' Portuguese names; hide says which sources a player may not read.
func AutoFail(cr combat.Creature, ability string, check, down bool, names map[string]string, hide func(combat.Source) bool) Failure {
	if check || !combat.AutoFailsSave(cr, ability) {
		return Failure{}
	}
	if down {
		return Failure{Reason: "A 0 pontos de vida"}
	}
	var hidden Failure
	for _, key := range failingConditions {
		switch {
		case !cr.Has(key):
		case hide == nil || !hide(combat.Source{Condition: key}):
			return Failure{Reason: names[key]}
		case hidden.Reason == "":
			hidden = Failure{Reason: names[key], Hidden: true}
		}
	}
	return hidden
}

// Failed says the save fails with no die.
func (f Failure) Failed() bool { return f.Reason != "" }

// Unless is no failure when a d20 was already drawn and held for an answer: that die stands.
func (f Failure) Unless(drawn bool) Failure {
	if drawn {
		return Failure{}
	}
	return f
}

// For is the reason as the reader reads it: a player reads "Outra fonte" for a hidden one.
func (f Failure) For(master bool) string {
	if f.Hidden && !master {
		return "Outra fonte"
	}
	return f.Reason
}
