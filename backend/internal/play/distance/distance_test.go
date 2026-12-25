package distance

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/beside"
)

var (
	sword   = Attack{Melee: true, ReachFt: 5, RangeFt: 5}
	glaive  = Attack{Melee: true, ReachFt: 10, RangeFt: 10}
	dagger  = Attack{Melee: true, Thrown: true, ReachFt: 5, RangeFt: 20, LongFt: 60}
	longArm = Attack{Melee: true, Thrown: true, ReachFt: 10, RangeFt: 20, LongFt: 60}
	bow     = Attack{RangeFt: 150, LongFt: 600}
	touch   = Attack{Melee: true}
)

func options(a Attack, master bool) []string {
	var out []string
	for _, o := range a.Options(master) {
		out = append(out, fmt.Sprintf("%s %d-%d", keys[o.GetDistance()], o.GetFromFt(), o.GetToFt()))
	}
	return out
}

// A weapon that is thrown and reaches past 5 ft has no "beside" for a player, and with nothing said it
// is in reach: thrown, as the chips the player reads.
func TestAThrownWeaponWithALongReach(t *testing.T) {
	t.Parallel()
	want := []string{"in_reach 0-20", "long 20-60", "beyond 60-0"}
	if got := options(longArm, false); !slices.Equal(got, want) {
		t.Errorf("the player's options = %v, want %v", got, want)
	}
	if got := options(longArm, true); !slices.Equal(got, append([]string{"beside 0-5"}, want...)) {
		t.Errorf("the master's options = %v", got)
	}
	if aim, err := longArm.Take(Ask{}); err != nil || aim.Is != inReach || aim.Ft != 20 {
		t.Errorf("nothing said = %+v, %v; want in reach at 20 ft", aim, err)
	}
	if _, err := longArm.Take(Ask{Said: near}); !errors.Is(err, ErrNotBeside) {
		t.Errorf("a player's beside = %v, want ErrNotBeside", err)
	}
}

func TestTheDistanceTaken(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		attack Attack
		ask    Ask
		is     playv1.AttackDistance
		ft     int32
		err    error
	}{
		"a sword, nothing said":           {attack: sword, is: near, ft: 5},
		"a touch, nothing said":           {attack: touch, is: near, ft: 5},
		"a sword, a player's beside":      {attack: sword, ask: Ask{Said: near}, is: near, ft: 5},
		"a dagger, nothing said":          {attack: dagger, is: near, ft: 5},
		"a glaive, nothing said":          {attack: glaive, is: inReach, ft: 10},
		"a bow, nothing said":             {attack: bow, is: inReach, ft: 150},
		"a bow beside, nothing said":      {attack: bow, ask: Ask{Beside: true}, is: near, ft: 5},
		"a player leaving a mark":         {attack: bow, ask: Ask{Said: long, Beside: true}, is: near, ft: 5},
		"the master leaving a mark":       {attack: bow, ask: Ask{Said: long, Beside: true, Master: true}, is: long, ft: 600},
		"beyond":                          {attack: bow, ask: Ask{Said: beyond, Beside: true}, is: beyond, ft: 605},
		"in reach with a sword":           {attack: sword, ask: Ask{Said: inReach, Master: true}, err: ErrNotFor},
		"long with no long range":         {attack: glaive, ask: Ask{Said: long, Master: true}, err: ErrNotFor},
		"a number that is not a distance": {attack: bow, ask: Ask{Said: 99, Master: true}, err: ErrNotFor},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			aim, err := tc.attack.Take(tc.ask)
			if !errors.Is(err, tc.err) || aim.Is != tc.is || aim.Ft != tc.ft {
				t.Errorf("Take = %+v, %v; want %v at %d ft, %v", aim, err, tc.is, tc.ft, tc.err)
			}
		})
	}
}

func TestMarks(t *testing.T) {
	t.Parallel()
	stored := beside.State{beside.PairOf("a", "b"): false}
	for name, tc := range map[string]struct {
		target  Target
		on, off int
	}{
		"from beside":                   {target: Target{ID: "c", Aim: Aim{Is: near}}, on: 1},
		"the master takes a mark off":   {target: Target{ID: "b", Aim: Aim{Is: long, Said: true}}, off: 1},
		"nothing said takes none off":   {target: Target{ID: "b", Aim: Aim{Is: inReach}}},
		"a farther one that had none":   {target: Target{ID: "c", Aim: Aim{Is: inReach, Said: true}}},
		"a map, where no aim is taken":  {target: Target{ID: "b"}},
		"beside one already marked too": {target: Target{ID: "b", Aim: Aim{Is: near, Said: true}}, on: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := Marks(stored, "a", []Target{tc.target})
			var on, off int
			if f != nil {
				on, off = len(f.On), len(f.Off)
			}
			if on != tc.on || off != tc.off {
				t.Errorf("Marks = %+v, want %d on and %d off", f, tc.on, tc.off)
			}
		})
	}
}

// A hold keeps the distance taken, which only the replay reads; what the call sent is still there.
func TestWhatAHoldKeeps(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		said      playv1.AttackDistance
		aim, twin Aim
	}{
		"nothing said":        {aim: Aim{Is: inReach, Ft: 150}},
		"the master's long":   {said: long, aim: Aim{Is: long, Ft: 600, Said: true}},
		"a player's in reach": {said: inReach, aim: Aim{Is: near, Ft: 5}},
		"twinned":             {said: beyond, aim: Aim{Is: beyond, Ft: 605}, twin: Aim{Is: near}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v := Keep(tc.said, tc.aim, tc.twin)
			aim, ok := bow.Held(v)
			if !ok || aim != tc.aim || Sent(v) != tc.said || Keep(v, Aim{Is: near}, Aim{}) != v {
				t.Errorf("Keep = %d: Held %+v, %v and Sent %v; want %+v and %v, kept once", v, aim, ok, Sent(v), tc.aim, tc.said)
			}
			if second, ok := bow.Held(Twin(v)); ok != (tc.twin.Is != unsaid) || second.Is != tc.twin.Is {
				t.Errorf("the twin's distance = %+v, %v; want %v", second, ok, tc.twin.Is)
			}
		})
	}
	if _, ok := bow.Held(inReach); ok || Keep(long, Aim{}, Aim{}) != long {
		t.Error("a number a call sends is read as kept, or a request with no distance taken is changed")
	}
}
