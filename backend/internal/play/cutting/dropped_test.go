package cutting

import "testing"

func TestDroppedNamesEveryKindOfHeldAction(t *testing.T) {
	t.Parallel()
	for kind, what := range map[string]string{
		"cast": "A conjuração", "attack": "O ataque", "damage": "O dano", "hit_rider": "O efeito de acerto",
		"contest": "A disputa", "contest_answer": "A resposta à disputa", "hide": "A tentativa de se esconder",
	} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			want := what + " de Toren esperava uma reação e não pôde acontecer depois das respostas (sem alvo)."
			if got := Dropped(kind, "Toren", "sem alvo"); got != want {
				t.Errorf("Dropped(%q) = %q, want %q", kind, got, want)
			}
		})
	}
}
