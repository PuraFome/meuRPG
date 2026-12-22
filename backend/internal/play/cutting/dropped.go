package cutting

import "fmt"

// heldActions is what the master's line calls a held action, by the kind of its hold.
var heldActions = map[string]string{
	"cast": "A conjuração", "attack": "O ataque", "damage": "O dano", "hit_rider": "O efeito de acerto",
	"contest": "A disputa", "contest_answer": "A resposta à disputa", "hide": "A tentativa de se esconder",
}

// Dropped is the master's line of a held action that could not happen after the answers: kind is the hold's, who the creature
// and why the refusal.
func Dropped(kind, who, why string) string {
	return fmt.Sprintf("%s de %s esperava uma reação e não pôde acontecer depois das respostas (%s).", heldActions[kind], who, why)
}
