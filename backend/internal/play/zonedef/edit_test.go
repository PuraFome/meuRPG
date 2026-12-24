package zonedef

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

func TestWellFormed(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		m    Members
		want bool
	}{
		"empty":    {Members{}, true},
		"two":      {Members{{ID: "a"}, {ID: "b"}}, true},
		"repeated": {Members{{ID: "a"}, {ID: "a", Near: true}}, false},
		"too long": {make(Members, MaxListed+1), false},
	} {
		if got := tt.m.WellFormed(); got != tt.want {
			t.Errorf("%s: WellFormed() = %v, want %v", name, got, tt.want)
		}
	}
}

func TestResolveDropsTheSparedOnesAlreadyListedAndRefusesToAddOne(t *testing.T) {
	t.Parallel()
	spared := func(id string) bool { return id == "ally" }
	got, ok := Resolve(Members{{ID: "ally"}}, Members{{ID: "ally"}, {ID: "foe"}}, spared)
	if !ok || !got.Same(Members{{ID: "foe"}}) {
		t.Errorf("Resolve() = %v, %v, want the foe alone", got, ok)
	}
	if _, ok := Resolve(Members{}, Members{{ID: "ally"}}, spared); ok {
		t.Error("Resolve() adds a spared creature")
	}
}

func TestEditOfAndChanged(t *testing.T) {
	t.Parallel()
	before := Members{{ID: "a"}, {ID: "b"}, {ID: "c", Near: true}}
	after := Members{{ID: "b", Near: true}, {ID: "c"}, {ID: "d"}}
	e := EditOf(before, after)
	if !slices.Equal(e.Added, []string{"c", "d"}) || !slices.Equal(e.Removed, []string{"a"}) || !slices.Equal(e.Near, []string{"b"}) {
		t.Errorf("EditOf() = %+v", e)
	}
	still := Members{{ID: "c", Near: true}}
	if e := EditOf(before, still); len(e.Near) > 0 || len(e.Added) > 0 || !slices.Equal(e.Removed, []string{"a", "b"}) {
		t.Errorf("EditOf() with one that stays near = %+v", e)
	}
	got := Changed(before, after)
	slices.Sort(got)
	if !slices.Equal(got, []string{"a", "b", "c", "d"}) {
		t.Errorf("Changed() = %v", got)
	}
}

func TestOutcome(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		already, caught, noSave bool
		want                    playv1.SpellZoneMemberOutcome
	}{
		{true, true, false, playv1.SpellZoneMemberOutcome_SPELL_ZONE_MEMBER_OUTCOME_ASKED_ALREADY},
		{false, false, false, playv1.SpellZoneMemberOutcome_SPELL_ZONE_MEMBER_OUTCOME_NOT_ASKED},
		{false, true, true, playv1.SpellZoneMemberOutcome_SPELL_ZONE_MEMBER_OUTCOME_DAMAGE_DUE},
		{false, true, false, playv1.SpellZoneMemberOutcome_SPELL_ZONE_MEMBER_OUTCOME_SAVE_ASKED},
	} {
		if got := Outcome(tt.already, tt.caught, tt.noSave); got != tt.want {
			t.Errorf("Outcome(%v, %v, %v) = %v, want %v", tt.already, tt.caught, tt.noSave, got, tt.want)
		}
	}
}
