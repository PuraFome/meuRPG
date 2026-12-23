package lingering

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

func round(n int32) *int32 { return &n }

func TestCastIDAndCarriedOn(t *testing.T) {
	t.Parallel()
	held := []Holder{{CastID: "a"}, {CastID: "b"}}
	for _, tt := range []struct {
		name    string
		held    []Holder
		cast    Cast
		carried string
		id      string
		same    bool
	}{
		{"the event's cast among the held", held, Cast{Found: true, ID: "b"}, "old", "b", false},
		{"the held group when the event names another", held, Cast{Found: true, ID: "z"}, "a", "a", true},
		{"nothing held takes the event's", nil, Cast{Found: true, ID: "z"}, "old", "z", false},
		{"brought in and not cast again", nil, Cast{}, "old", "", true},
		{"cast again with no id", nil, Cast{Found: true}, "old", "", false},
	} {
		if got := CastID(tt.held, tt.cast); got != tt.id || CarriedOn(tt.cast, got, tt.carried) != tt.same {
			t.Errorf("%s: id = %q, carried on %v; want %q, %v", tt.name, got, CarriedOn(tt.cast, got, tt.carried), tt.id, tt.same)
		}
	}
}

func TestHeld(t *testing.T) {
	t.Parallel()
	all := []Holder{{Caster: "c", SpellKey: "s", CastID: "1"}, {CastID: "2", SpellKey: "s"}, {Caster: "d", SpellKey: "s", CastID: "3"}, {Caster: "c", SpellKey: "t", CastID: "4"}}
	if got := Held(all, "c", "s", "2"); len(got) != 2 || got[0].CastID != "1" || got[1].CastID != "2" || len(all) != 4 {
		t.Errorf("Held() = %v over %v", got, all)
	}
	if got := Of(all, "3"); len(got) != 1 || got[0].Caster != "d" {
		t.Errorf("Of() = %v", got)
	}
}

func TestLeft(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		held  []Holder
		round int32
		spell int
		cast  Cast
		want  int32 // -1: no time to count
		over  bool
	}{
		{"the longest effect", []Holder{{EndsRound: round(5)}, {EndsRound: round(11)}}, 3, 60, Cast{Round: 1}, 48, false},
		{"its effects ran out", []Holder{{EndsRound: round(3)}}, 3, 60, Cast{Round: 1}, 0, true},
		{"the spell's time less the rounds since the cast", []Holder{{}}, 4, 600, Cast{Round: 2}, 588, false},
		{"all of the spell's time passed", nil, 11, 60, Cast{Round: 1}, 0, true},
		{"a spell with no time", nil, 4, 0, Cast{Round: 2}, -1, false},
	} {
		left := Left(tt.held, tt.round, tt.spell, tt.cast)
		got, over := left.Seconds, left.Over
		seconds := int32(-1)
		if got != nil {
			seconds = *got
		}
		if over != tt.over || (!over && seconds != tt.want) {
			t.Errorf("%s: Left() = %d, over %v; want %d, %v", tt.name, seconds, over, tt.want, tt.over)
		}
	}
}

func TestCopyOf(t *testing.T) {
	t.Parallel()
	brought := Running{ID: "r", SpellKey: "s", Seconds: 60}
	effect := []Holder{{Caster: "c", SpellKey: "s", CastID: "n", EndsRound: round(11)}}
	for _, tt := range []struct {
		name    string
		all     []Holder
		running Running
		cast    Cast
		round   int32
		id      string
		carried bool
		seconds int32 // -1: none left
	}{
		{"carried with nothing timed loses the rounds of the combat", nil, brought, Cast{}, 4, "r", true, 42},
		{"carried past its time", nil, brought, Cast{}, 11, "r", true, -1},
		{"cast again in the combat takes the new cast", effect, brought, Cast{Found: true, ID: "n", Round: 2}, 3, "n", false, 48},
	} {
		got := CopyOf(tt.all, "c", "s", tt.running, tt.cast, tt.round, 60)
		seconds := int32(-1)
		if got.Time.Seconds != nil {
			seconds = *got.Time.Seconds
		}
		if got.ID != tt.id || got.Carried != tt.carried || seconds != tt.seconds || got.Time.Over != (tt.seconds < 0) {
			t.Errorf("%s: CopyOf() = %+v with %d seconds", tt.name, got, seconds)
		}
	}
}

func TestLongest(t *testing.T) {
	t.Parallel()
	over, short, long, endless := Time{Over: true}, Time{Seconds: round(6)}, Time{Seconds: round(48)}, Time{}
	for _, tt := range []struct {
		name  string
		times []Time
		want  int
	}{
		{"the only one", []Time{over}, 0},
		{"the one with time left, wherever it stands", []Time{over, short, long}, 2},
		{"a spell with no time outlasts a counted one", []Time{long, endless, short}, 1},
		{"the first of equals", []Time{short, short}, 0},
	} {
		if got := Longest(tt.times); got != tt.want {
			t.Errorf("%s: Longest() = %d, want %d", tt.name, got, tt.want)
		}
	}
}

func TestMayReadAndUnion(t *testing.T) {
	t.Parallel()
	if !MayRead(nil, "a") || MayRead([]string{}, "a") || !MayRead([]string{"a"}, "a") || MayRead([]string{"b"}, "a") {
		t.Error("MayRead() must keep out who is not listed, and nobody when there is no list")
	}
	first := []string{"b"}
	if got := Union(first, []string{"a", "b"}); !slices.Equal(got, []string{"a", "b"}) || !slices.Equal(first, []string{"b"}) {
		t.Errorf("Union() = %v, the slice given now %v", got, first)
	}
	if got := Union(nil, nil); got == nil {
		t.Error("Union() of nothing = nil, want an empty slice")
	}
}

func TestHearers(t *testing.T) {
	t.Parallel()
	pc := link.Character{ID: "pc", Player: true, PlayerUserID: "ana"}
	npc := link.Character{ID: "npc"}
	for name, tc := range map[string]struct {
		gone     Effect
		lookUp   []string
		everyone bool
	}{
		"for its owner":             {Effect{On: "pc", Visible: true}, []string{"caster", "pc"}, false},
		"for every player":          {Effect{On: "pc", Visible: true, All: true}, []string{"caster", "pc"}, true},
		"hidden from the players":   {Effect{On: "pc", All: true}, []string{"caster"}, false},
		"on an NPC, for the master": {Effect{On: "npc", Visible: true, All: true}, []string{"caster", "npc"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			gone := []Effect{tc.gone}
			if got := LookUp("caster", gone); !slices.Equal(got, tc.lookUp) {
				t.Errorf("LookUp = %v, want %v", got, tc.lookUp)
			}
			users, everyone := Hearers([]link.Character{pc, npc}, gone)
			if !slices.Equal(users, []string{"ana"}) || everyone != tc.everyone {
				t.Errorf("Hearers = %v, %v; want [ana], %v", users, everyone, tc.everyone)
			}
		})
	}
}
