package copies

import (
	"slices"
	"strings"
	"testing"
)

// row is a combatant of a test, written "label", "label?" (hidden, never shown) or "label!" (shown just now, never
// read before).
func row(spec, name string) Copy {
	c := Copy{ID: spec, Label: strings.TrimRight(spec, "?!")}
	if strings.HasSuffix(spec, "?") {
		c.Hidden = true
	}
	if c.Label != spec {
		c.Unread = &name
	}
	return c
}

func TestPlan(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		rows []string
		want []string // "was>is", in the order of the changes
	}{
		{"nothing shown", []string{"Bandido 1?", "Bandido 2?"}, nil},
		{"one hidden shown alone takes the plain name", []string{"Bandido 1?", "Bandido 2!", "Bandido 3?"}, []string{"Bandido 2>Bandido"}},
		{"the first keeps its number", []string{"Bandido 1!", "Bandido 2?"}, []string{"Bandido 1>Bandido 1"}},
		{"three shown together keep theirs", []string{"Bandido 1!", "Bandido 2!", "Bandido 3!"}, []string{"Bandido 1>Bandido 1", "Bandido 2>Bandido 2", "Bandido 3>Bandido 3"}},
		{"a group with a gap, in the order of the old numbers", []string{"Bandido 3!", "Bandido 1!", "Bandido 2?"}, []string{"Bandido 1>Bandido 1", "Bandido 3>Bandido 2", "Bandido 2?>Bandido 3"}},
		{"the number after the one read is kept", []string{"Goblin 1", "Goblin 2!"}, []string{"Goblin 2>Goblin 2"}},
		{"the plain name read counts as 1", []string{"Goblin", "Goblin 2!"}, []string{"Goblin 2>Goblin 2"}},
		{"the plain one shown after a 1 read", []string{"Goblin 1", "Goblin!"}, []string{"Goblin>Goblin 2"}},
		{"a number read further on leaves the lowest free", []string{"Goblin 1", "Goblin 5", "Goblin 3!"}, []string{"Goblin 3>Goblin 2"}},
		{"a lower number hidden stays where it is", []string{"Goblin 1?", "Goblin 2!"}, []string{"Goblin 2>Goblin"}},
		{"a hidden one whose label is taken moves", []string{"Goblin 1", "Goblin 2?", "Goblin 4!"}, []string{"Goblin 4>Goblin 2", "Goblin 2?>Goblin 3"}},
		{"a hidden one whose label a newcomer took moves", []string{"Goblin 1", "Goblin 1?", "Goblin 2?"}, []string{"Goblin 1?>Goblin 3"}},
		{"a newcomer with the plain name", []string{"Goblin", "Goblin?"}, []string{"Goblin?>Goblin 2"}},
		{"another creature's name is no copy", []string{"Goblin Boss", "Goblin 2!"}, []string{"Goblin 2>Goblin"}},
		{"each name on its own", []string{"Goblin 2!", "Orc 2!"}, []string{"Goblin 2>Goblin", "Orc 2>Orc"}},
	}
	for _, tt := range cases {
		rows := make([]Copy, len(tt.rows))
		for i, spec := range tt.rows {
			name := "Goblin"
			switch {
			case strings.HasPrefix(spec, "Bandido"):
				name = "Bandido"
			case strings.HasPrefix(spec, "Orc"):
				name = "Orc"
			}
			rows[i] = row(spec, name)
		}
		var got []string
		for _, c := range Plan(rows) {
			if shown := !c.Was.Hidden; shown && c.Now.Unread != nil {
				t.Errorf("%s: %s was shown and stays unread", tt.name, c.Now.Label)
			}
			got = append(got, c.Was.ID+">"+c.Now.Label)
		}
		for i := range got {
			got[i] = strings.Replace(got[i], "!>", ">", 1)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: Plan(%v) = %q, want %q", tt.name, tt.rows, got, tt.want)
		}
	}
}

func TestJoin(t *testing.T) {
	t.Parallel()
	hidden := []Copy{row("Goblin 1?", "Goblin"), row("Goblin 2?", "Goblin")}
	read := []Copy{row("Goblin 1", ""), row("Goblin 2", "")}
	cases := []struct {
		name   string
		count  int
		hidden bool
		rows   []Copy
		want   []string
	}{
		{"shown beside hidden ones", 1, false, hidden, []string{"Goblin"}},
		{"shown group beside hidden ones", 2, false, hidden, []string{"Goblin 1", "Goblin 2"}},
		{"hidden after all", 1, true, hidden, []string{"Goblin 3"}},
		{"after numbered ones read", 1, false, read, []string{"Goblin 3"}},
		{"hidden after the ones read", 2, true, read, []string{"Goblin 3", "Goblin 4"}},
	}
	for _, tt := range cases {
		if got := Join("Goblin", tt.count, tt.hidden, tt.rows); !slices.Equal(got, tt.want) {
			t.Errorf("%s: Join() = %q, want %q", tt.name, got, tt.want)
		}
	}
	if got := Unread("Goblin", false); got != nil {
		t.Errorf("Unread(shown) = %q, want nil", *got)
	}
	long := strings.Repeat("a", MaxLabel)
	if got := Unread(long, true); got == nil || *got != Base(long) || len(*got) != MaxLabel-4 {
		t.Errorf("Unread(long) = %v, want the base name", got)
	}
}
