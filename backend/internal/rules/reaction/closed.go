package reaction

import "fmt"

// MasterClosedText is the sentence a window that closed by itself leaves for the master. The window of
// Legendary Resistance is his alone, with no reactor to name.
func MasterClosedText(reason Reason, kind Kind, name, label string) string {
	if kind == LegendaryResistance {
		return "A Resistência Lendária fechou: o gatilho não vale mais."
	}
	switch reason {
	case ReasonReactionSpent:
		return fmt.Sprintf("%s de %s fechou: a reação já foi usada.", name, label)
	case ReasonReactorIncapacitated:
		return fmt.Sprintf("%s de %s fechou: não pode reagir.", name, label)
	}
	switch kind {
	case CounterspellKind:
		return fmt.Sprintf("A Contramágica de %s fechou: a magia já foi anulada.", label)
	case Concentration:
		return fmt.Sprintf("O teste de concentração de %s fechou: a concentração já acabou.", label)
	}
	return fmt.Sprintf("%s de %s fechou: o gatilho não vale mais.", name, label)
}
