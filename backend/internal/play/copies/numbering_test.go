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
		{"two hidden with one label", []string{"Goblin 2?", "Goblin 3?", "Goblin 2?"}, []string{"Goblin 2?>Goblin 1"}},
		{"each name on its own", []string{"Goblin 2!", "Orc 2!"}, []string{"Goblin 2>Goblin", "Orc 2>Orc"}},
	}
	for _, tt := range cases {
		if got := planned(t, tt.rows); !slices.Equal(got, tt.want) {
			t.Errorf("%s: Plan(%v) = %q, want %q", tt.name, tt.rows, got, tt.want)
		}
	}
}

// planned runs Plan on the rows of specs and writes each change "was>is".
func planned(t *testing.T, specs []string) (got []string) {
	t.Helper()
	rows := make([]Copy, len(specs))
	for i, spec := range specs {
		name := "Goblin"
		switch {
		case strings.HasPrefix(spec, "Bandido"):
			name = "Bandido"
		case strings.HasPrefix(spec, "Orc"):
			name = "Orc"
		}
		rows[i] = row(spec, name)
	}
	for _, c := range Plan(rows) {
		if !c.Was.Hidden && c.Now.Unread != nil {
			t.Errorf("%s was shown and stays unread", c.Now.Label)
		}
		got = append(got, strings.TrimSuffix(c.Was.ID, "!")+">"+c.Now.Label)
	}
	return got
}

// The record of a change holds numbers alone, and gives the old label back from the row as the change left it.
func TestRecordAndBack(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		base     string
		was, now string
		read     bool // the change left the copy read
		old, new uint64
	}{
		{"shown with the plain name", "Goblin", "Goblin 2", "Goblin", true, 2, 0},
		{"moved on", "Goblin", "Goblin", "Goblin 3", false, 0, 3},
		{"a name that ends in a number, plain", "Unit 7", "Unit 7 2", "Unit 7", true, 2, 0},
		{"a name that ends in a number, numbered", "Unit 7", "Unit 7", "Unit 7 2", true, 0, 2},
		{"a name that ends in a number, moved on", "Unit 7", "Unit 7 2", "Unit 7 3", false, 2, 3},
	}
	for _, tt := range cases {
		now := Copy{ID: "a", Label: tt.now, Hidden: true}
		if !tt.read {
			now.Unread = &tt.base
		}
		rec := Change{Was: Copy{ID: "a", Label: tt.was, Unread: &tt.base, Hidden: true}, Now: now}.Record()
		if want := (Record{ID: "a", Old: tt.old, New: tt.new, Unread: true}); rec != want {
			t.Errorf("%s: Record() = %+v, want %+v", tt.name, rec, want)
		}
		back := Back([]Copy{now}, []Record{rec})
		if len(back) != 1 || back[0].Label != tt.was || back[0].Unread == nil || *back[0].Unread != tt.base {
			t.Errorf("%s: Back() = %+v, want %q unread", tt.name, back, tt.was)
		}
	}
}

func TestBackLeavesWhatIsReadAndInSight(t *testing.T) {
	t.Parallel()
	recs := []Record{{ID: "a", Old: 2, Unread: true}, {ID: "gone", Old: 1, Unread: true}}
	if got := Back([]Copy{{ID: "a", Label: "Goblin"}}, recs); got != nil {
		t.Errorf("Back() = %+v, want nothing", got)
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
