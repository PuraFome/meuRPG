package reach

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

func spellWith(key string, o *rulesv1.MetamagicOption) *rulesv1.SpellOption {
	return &rulesv1.SpellOption{Spell: &rulesv1.Spell{Key: key}, MetamagicOptions: []*rulesv1.MetamagicOption{o}}
}

func TestDistantSpellsNeedTheOptionAllowedAndThePointsToPayIt(t *testing.T) {
	t.Parallel()
	ok := &rulesv1.MetamagicOption{Key: rules.MetamagicDistant, Allowed: true, Cost: 1}
	spells := []*rulesv1.SpellOption{
		spellWith("spell:hold-person", ok),
		spellWith("spell:shield", &rulesv1.MetamagicOption{Key: rules.MetamagicDistant, Allowed: false, Cost: 1}),
		spellWith("spell:bless", &rulesv1.MetamagicOption{Key: rules.MetamagicSubtle, Allowed: true, Cost: 1}),
	}
	if got := DistantSpells(spells, 1); len(got) != 1 || !got["spell:hold-person"] {
		t.Errorf("DistantSpells(1 point) = %v, want only Hold Person", got)
	}
	if got := DistantSpells(spells, 0); len(got) != 0 {
		t.Errorf("DistantSpells(0 points) = %v, want none", got)
	}
}

func TestMarkTooFarDistant(t *testing.T) {
	t.Parallel()
	at := func(ft int32) *int32 { return &ft }
	cases := []struct {
		name   string
		d      Doubled
		target *playv1.TargetInReach
		want   bool
	}{
		{"within the doubled range", Doubled{Limit: 120, Limited: true, Can: true}, &playv1.TargetInReach{TooFar: true, DistanceFt: at(120)}, false},
		{"beyond the doubled range", Doubled{Limit: 120, Limited: true, Can: true}, &playv1.TargetInReach{TooFar: true, DistanceFt: at(130)}, true},
		{"the slack counts", Doubled{Limit: 120, Limited: true, Slack: 10, Can: true}, &playv1.TargetInReach{TooFar: true, DistanceFt: at(130)}, false},
		{"the caster is never too far", Doubled{Limit: 0, Limited: true, Can: true}, &playv1.TargetInReach{CombatantId: "me", DistanceFt: at(0)}, false},
		{"cannot be Distant: as too_far", Doubled{Limit: 120, Limited: true}, &playv1.TargetInReach{TooFar: true, DistanceFt: at(120)}, true},
		{"unknown distance: as too_far", Doubled{Limit: 120, Limited: true, Can: true}, &playv1.TargetInReach{TooFar: true}, true},
		{"no limit", Doubled{Can: true}, &playv1.TargetInReach{DistanceFt: at(500)}, false},
	}
	for _, tc := range cases {
		MarkTooFarDistant([]*playv1.TargetInReach{tc.target}, "me", tc.d)
		if tc.target.GetTooFarDistant() != tc.want {
			t.Errorf("%s: too_far_distant = %v, want %v", tc.name, tc.target.GetTooFarDistant(), tc.want)
		}
	}
}

func TestACantripMadeWithAWeaponIsNoOpportunityAttack(t *testing.T) {
	t.Parallel()
	dagger := link.Attack{Melee: true}
	row := dagger
	row.CastSpellKey = "spell:lamina-de-brasa@mesa"
	if !Opportunity(dagger) || Opportunity(row) {
		t.Errorf("opportunity: dagger %v, row %v, want true and false", Opportunity(dagger), Opportunity(row))
	}
}
