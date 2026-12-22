package cutting

import "fmt"

// Line is what a combat's log says of a Cutting Words, over plain values, for one reader.
type Line struct {
	// Bard is the bard's label and By the sentence's tail that says the master answered for the bard, "" otherwise.
	Bard, By   string
	Die, Sides int32
	// Roll is the roll the die came off: "attack" (also ""), "damage" or "test".
	Roll string
	// Roller is the creature that rolled, "" when the reader is not given its name. Other is its label for the master's line of a die
	// that did nothing.
	Roller, Other string
	// Full says the line carries the numbers and, for a die that did nothing, why.
	Full bool
	// Ineffect says the die did nothing, NeverRolled that the roll's numbers are never read and Waiting that it is not written yet.
	Ineffect, NeverRolled, Waiting bool
	// AC and Hit are an attack's armor class and whether it hit, Before and After the total without and with the die off.
	AC, Before, After int32
	Hit               bool
}

// Text is the line in the app's language.
func (l Line) Text() string {
	if l.Ineffect {
		return l.ineffective()
	}
	target, kindText := "o ataque", "do ataque"
	switch l.Roll {
	case "damage":
		target, kindText = "o dano", "da jogada de dano"
	case "test":
		target, kindText = "o teste", "do teste"
	}
	actor := ""
	if l.Roller != "" {
		actor = " de " + l.Roller
	}
	if l.Full {
		return l.full(kindText, actor)
	}
	return l.short(target, actor)
}

// full is the line with the numbers the roll became, or, while its roll is not written, none of them. A roll whose numbers are never
// read says no more than it knows.
func (l Line) full(kindText, actor string) string {
	die := fmt.Sprintf("%s usou Palavras de Interrupção: d%d (%d) subtraído %s%s", l.Bard, l.Sides, l.Die, kindText, actor)
	if l.NeverRolled {
		return die + "." + l.By
	}
	if l.Waiting {
		return die + " (aguardando a rolagem)." + l.By
	}
	tail := ""
	if l.attack() {
		word := "errou"
		if l.Hit {
			word = "acertou"
		}
		tail = fmt.Sprintf(" contra CA %d: %s", l.AC, word)
	}
	return fmt.Sprintf("%s: %d → %d%s.%s", die, l.Before, l.After, tail, l.By)
}

// short is the line without them: an attack's outcome in a word, else no more than "diminuiu".
func (l Line) short(target, actor string) string {
	verb := "diminuiu"
	if !l.Waiting && l.attack() {
		verb = "errou"
		if l.Hit {
			verb = "ainda acertou"
		}
	}
	return fmt.Sprintf("%s usou Palavras de Interrupção: %s%s %s.%s", l.Bard, target, actor, verb, l.By)
}

// attack says the die came off an attack roll, which is also what an unnamed roll is.
func (l Line) attack() bool { return l.Roll == "attack" || l.Roll == "" }

// ineffective is the line of a die that did nothing: the master reads why.
func (l Line) ineffective() string {
	if !l.Full {
		return fmt.Sprintf("%s usou Palavras de Interrupção: sem efeito.%s", l.Bard, l.By)
	}
	other := l.Other
	if other == "" {
		other = "o alvo"
	}
	return fmt.Sprintf("%s usou Palavras de Interrupção: d%d (%d), sem efeito: %s não ouve o bardo ou é imune a enfeitiçar.", l.Bard, l.Sides, l.Die, other)
}
