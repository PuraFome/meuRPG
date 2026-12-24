package beside

import (
	"encoding/json"
	"reflect"
	"testing"
)

func said(t *testing.T, id string, f Fact) Event {
	t.Helper()
	body, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	return Event{ID: id, Kind: "attack_rolled", Fact: body}
}

func on(a, b string) Fact { return Fact{On: []Pair{PairOf(a, b)}, New: true} }

func fold(t *testing.T, events ...Event) State {
	t.Helper()
	s, err := Fold(events)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFoldReadsOnThenOffThenFell(t *testing.T) {
	t.Parallel()
	ab, ac := PairOf("a", "b"), PairOf("a", "c")
	for name, tc := range map[string]struct {
		events []Event
		want   State
	}{
		"nothing said":         {events: []Event{{ID: "1", Kind: "attack_rolled"}}, want: State{}},
		"on":                   {events: []Event{said(t, "1", on("b", "a"))}, want: State{ab: true}},
		"on and off in one":    {events: []Event{said(t, "1", Fact{On: []Pair{ab, ac}, Off: []Pair{ab}})}, want: State{ac: false}},
		"off later":            {events: []Event{said(t, "1", on("a", "b")), said(t, "2", Fact{Off: []Pair{ab}})}, want: State{}},
		"fell takes all":       {events: []Event{said(t, "1", on("a", "b")), said(t, "2", on("a", "c")), said(t, "3", Fact{Fell: []string{"a"}})}, want: State{}},
		"on and fell in one":   {events: []Event{said(t, "1", Fact{On: []Pair{ab}, Fell: []string{"b"}})}, want: State{}},
		"new until turn ended": {events: []Event{said(t, "1", on("a", "b")), {ID: "2", Kind: KindTurnEnded}}, want: State{ab: false}},
		"on again is not new":  {events: []Event{said(t, "1", on("a", "b")), {ID: "2", Kind: KindTurnEnded}, said(t, "3", on("a", "b"))}, want: State{ab: false}},
		"the master's on":      {events: []Event{said(t, "1", Fact{On: []Pair{ab}})}, want: State{ab: false}},
		"an undone event says nothing": {
			events: []Event{said(t, "1", on("a", "b")), {ID: "2", Kind: KindUndone, Undone: "1"}},
			want:   State{},
		},
		"an undo takes back the older ones it names": {
			events: []Event{
				said(t, "1", on("a", "b")), said(t, "2", Fact{Off: []Pair{ab}}),
				{ID: "3", Kind: KindUndone, Undone: "x", UndoneAlso: []byte(`["2"]`)},
			},
			want: State{ab: true},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := fold(t, tc.events...); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Fold = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAmongKeepsOppositeSidesStillIn(t *testing.T) {
	t.Parallel()
	s := State{PairOf("a", "b"): true, PairOf("a", "c"): false, PairOf("a", "gone"): false}
	got := s.Among(map[string]string{"a": "party", "b": "enemy", "c": "party"})
	if want := (State{PairOf("a", "b"): true}); !reflect.DeepEqual(got, want) {
		t.Errorf("Among = %v, want %v", got, want)
	}
	if !got.Has("b", "a") || !got.New("b", "a") || len(got.PairsOf("a")) != 1 || got.PairsOf("b")[0].Other("b") != "a" {
		t.Errorf("the pair reads wrong: %v", got)
	}
}

func TestFoldRefusesWhatItCannotRead(t *testing.T) {
	t.Parallel()
	for name, e := range map[string]Event{
		"a fact": {ID: "1", Fact: []byte(`[`)},
		"a list": {ID: "1", Kind: KindUndone, UndoneAlso: []byte(`{`)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := Fold([]Event{e}); err == nil {
				t.Error("Fold = nil error")
			}
		})
	}
}

func TestWatchersAreThoseWhoSeeTheOtherEnd(t *testing.T) {
	t.Parallel()
	fighters := []Fighter{{ID: "a", User: "ana"}, {ID: "b", Hidden: true}, {ID: "c", User: "bia"}, {ID: "d", User: "caio"}}
	for name, tc := range map[string]struct {
		id      string
		changed []string
		want    []string
	}{
		"a hidden one tells nobody":  {id: "b", changed: []string{"a"}, want: nil},
		"both ends, each once":       {id: "a", changed: []string{"c", "b"}, want: []string{"ana", "bia"}},
		"an unchanged one is no end": {id: "b", changed: []string{"d"}, want: nil},
	} {
		if got := Watchers(tc.id, tc.changed, fighters); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: Watchers = %v, want %v", name, got, tc.want)
		}
	}
}

func TestListedLeavesADefeatedOneAlone(t *testing.T) {
	t.Parallel()
	fighters := []Fighter{{ID: "a", Side: "party"}, {ID: "down", Side: "enemy", Defeated: true}, {ID: "up", Side: "enemy"}}
	fact, changed := State{}.Listed("a", "party", []string{"up"}, fighters)
	if want := (&Fact{On: []Pair{{"a", "up"}}}); !reflect.DeepEqual(fact, want) {
		t.Errorf("fact = %+v, want %+v: a defeated one not listed is left out", fact, want)
	}
	if want := []string{"up"}; !reflect.DeepEqual(changed, want) {
		t.Errorf("changed = %v, want %v", changed, want)
	}
}
