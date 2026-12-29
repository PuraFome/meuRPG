package zonemove

import (
	"reflect"
	"testing"
)

func TestChangedKeepsOnlyWhatTheMoveChanged(t *testing.T) {
	t.Parallel()
	type creature = Creature[int]
	place := Place{Zone: "beam", Col: 3, Row: 4}
	before := []creature{
		{ID: "ogre", HP: new(59), Conditions: []string{"prone"}},
		{ID: "druid", Economy: Economy{Bonus: true}},
		{ID: "goblin", HP: new(7)},
		{ID: "gone", HP: new(1)},
	}
	after := []creature{
		{ID: "druid", Economy: Economy{Action: true, Bonus: true}},
		{ID: "goblin", HP: new(7), Conditions: []string{"restrained"}},
		{ID: "ogre", HP: new(49), Conditions: []string{"prone"}},
	}
	want := &Undo[int]{
		Place: place, HP: map[string]int{"ogre": 59}, Left: map[string]int{"ogre": 49}, Conditions: map[string][]string{"goblin": {}},
		Economy: map[string]Economy{"druid": {Bonus: true}},
	}
	if got := Changed(place, before, after, func(a, b int) bool { return a == b }); !reflect.DeepEqual(got, want) {
		t.Errorf("Changed() = %+v, want %+v", got, want)
	}
}

func TestOpened(t *testing.T) {
	t.Parallel()
	after := []string{"a", "b", "c"}
	if got := Opened([]string{"b"}, after); !reflect.DeepEqual(got, []string{"a", "c"}) {
		t.Errorf("Opened() = %v, want [a c]", got)
	}
	if !reflect.DeepEqual(after, []string{"a", "b", "c"}) {
		t.Errorf("Opened() changed its input: %v", after)
	}
}
