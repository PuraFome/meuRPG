package statblock

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

func TestTooBig(t *testing.T) {
	t.Parallel()
	medium := &rules.ActionHitCondition{MaxSize: "Medium"}
	for size, want := range map[string]bool{"small": false, "medium": false, "large": true, "huge": true} {
		if got := TooBig(medium, size); got != want {
			t.Errorf("TooBig(Medium, %s) = %v, want %v", size, got, want)
		}
	}
	if TooBig(&rules.ActionHitCondition{}, "gargantuan") || TooBig(nil, "gargantuan") {
		t.Error("an attack with no size limit, or no grapple, has no creature too big")
	}
}

func TestRestraint(t *testing.T) {
	t.Parallel()
	const r, g = "condition:restrained", "condition:grappled"
	for name, tc := range map[string]struct {
		conditions, effects []string
		byHold, gives       bool
		want                []string
		wantByHold          bool
	}{
		"the hold gives it":                  {[]string{g}, nil, false, true, []string{g, r}, true},
		"it was there by hand":               {[]string{r, g}, nil, false, true, []string{r, g}, false},
		"it was there by an effect":          {[]string{r, g}, []string{r}, false, true, []string{r, g}, true},
		"the same hold again keeps it":       {[]string{r, g}, nil, true, true, []string{r, g}, true},
		"another hold that gives none":       {[]string{r, g}, nil, true, false, []string{g}, false},
		"another that gives none, an effect": {[]string{r, g}, []string{r}, true, false, []string{r, g}, false},
		"no restraint at all":                {[]string{g}, nil, false, false, []string{g}, false},
	} {
		got, byHold := Restraint(tc.conditions, tc.effects, tc.byHold, tc.gives)
		if !slices.Equal(got, tc.want) || byHold != tc.wantByHold {
			t.Errorf("%s: %v %v, want %v %v", name, got, byHold, tc.want, tc.wantByHold)
		}
	}
}

func TestLetGo(t *testing.T) {
	t.Parallel()
	const r, g = "condition:restrained", "condition:grappled"
	if got := LetGo([]string{g, r}, nil, true); len(got) != 0 {
		t.Errorf("the hold's restraint stays: %v", got)
	}
	if got := LetGo([]string{g, r}, nil, false); !slices.Equal(got, []string{r}) {
		t.Errorf("another's restraint = %v, want it to stay", got)
	}
	if got := LetGo([]string{g, r}, []string{r}, true); !slices.Equal(got, []string{r}) {
		t.Errorf("an effect's restraint = %v, want it to stay", got)
	}
	if got := LetGo([]string{g}, []string{g}, false); !slices.Equal(got, []string{g}) {
		t.Errorf("an effect's grapple = %v, want it to stay", got)
	}
}

func TestFull(t *testing.T) {
	t.Parallel()
	holds := []Hold{{"croc", "toren", "bite"}, {"croc", "brisa", "tail"}, {"other", "pens", "bite"}}
	if got := Full(holds, "croc", "bite", 1, "goblin"); !slices.Equal(got, []string{"toren"}) {
		t.Errorf("one more than one = %v, want toren", got)
	}
	for name, got := range map[string][]string{
		"the held target again": Full(holds, "croc", "bite", 1, "toren"),
		"two may be held":       Full(holds, "croc", "bite", 2, "goblin"),
		"no limit":              Full(holds, "croc", "bite", 0, "goblin"),
		"another attack":        Full(holds, "croc", "claw", 1, "goblin"),
	} {
		if got != nil {
			t.Errorf("%s: %v, want none", name, got)
		}
	}
}
