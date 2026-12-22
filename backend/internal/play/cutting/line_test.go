package cutting

import "testing"

func TestTheLineOfACutByReader(t *testing.T) {
	t.Parallel()
	base := Line{Bard: "Bardo", Die: 4, Sides: 6, Roller: "Pipo", AC: 12, Before: 15, After: 11}
	cases := []struct {
		name string
		set  func(*Line)
		want string
	}{
		{"the master's attack", func(l *Line) { l.Master = true }, "Bardo usou Palavras de Interrupção: d6 (4) subtraído do ataque de Pipo: 15 → 11 contra CA 12: errou."},
		{"the master's check", func(l *Line) { l.Master, l.Roll = true, "test" }, "Bardo usou Palavras de Interrupção: d6 (4) subtraído do teste de Pipo: 15 → 11."},
		{"the master waiting", func(l *Line) { l.Master, l.Waiting = true, true }, "Bardo usou Palavras de Interrupção: d6 (4) subtraído do ataque de Pipo (aguardando a rolagem)."},
		{"the master, never rolled", func(l *Line) { l.Master, l.Waiting, l.NeverRolled = true, true, true }, "Bardo usou Palavras de Interrupção: d6 (4) subtraído do ataque de Pipo."},
		{"the master, no effect", func(l *Line) { l.Master, l.Ineffect = true, true }, "Bardo usou Palavras de Interrupção: d6 (4), sem efeito: o alvo não ouve o bardo ou é imune a enfeitiçar."},
		{"a player's hit", func(l *Line) { l.Hit = true }, "Bardo usou Palavras de Interrupção: o ataque de Pipo ainda acertou."},
		{"a player's damage", func(l *Line) { l.Roll = "damage" }, "Bardo usou Palavras de Interrupção: o dano de Pipo diminuiu."},
		{"a player waiting", func(l *Line) { l.Waiting, l.Roller = true, "" }, "Bardo usou Palavras de Interrupção: o ataque diminuiu."},
	}
	for _, tc := range cases {
		line := base
		tc.set(&line)
		if got := line.Text(); got != tc.want {
			t.Errorf("%s: Text() = %q, want %q", tc.name, got, tc.want)
		}
	}
}
