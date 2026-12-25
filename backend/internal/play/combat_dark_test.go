package play

import (
	"slices"
	"testing"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The dark, a cloud and a magical Darkness count for the two sides of an attack (SRD 5.1, "Unseen Attackers and Targets").

const (
	unseenAttacker = playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_UNSEEN_ATTACKER
	unseenTarget   = playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_UNSEEN_TARGET
	otherSource    = playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_OTHER_SOURCE
)

const (
	darkNormal = playv1.RollMode_ROLL_MODE_NORMAL
	darkAdv    = playv1.RollMode_ROLL_MODE_ADVANTAGE
	darkDis    = playv1.RollMode_ROLL_MODE_DISADVANTAGE
)

// darkRead is a mode and exactly these kinds, in any order.
type darkRead struct {
	mode  playv1.RollMode
	kinds []playv1.AdvantageSourceKind
}

func wantSources(t *testing.T, what string, mode playv1.RollMode, sources []*playv1.AdvantageSource, want darkRead) {
	t.Helper()
	var got []playv1.AdvantageSourceKind
	for _, s := range sources {
		got = append(got, s.GetKind())
	}
	slices.Sort(got)
	slices.Sort(want.kinds)
	if mode != want.mode || !slices.Equal(got, want.kinds) {
		t.Errorf("%s: %v %v, want %v %v", what, mode, got, want.mode, want.kinds)
	}
}

// firstTarget is the label among the targets of the combatant's first attack that lists it, and that attack's key.
func (a *armed) firstTarget(t *testing.T, u *user, e *playv1.Encounter, attacker, label string) (*playv1.TargetInReach, string) {
	t.Helper()
	o := a.mustOptions(t, u, e, attacker)
	for _, at := range o.GetAttackTargets() {
		if tg := targetOf(o, at.GetAttackKey(), label); tg != nil {
			return tg, at.GetAttackKey()
		}
	}
	t.Fatalf("%s has no attack on %s", attacker, label)
	return nil, ""
}

// wantOptionsAndRoll checks what u reads of the attack in the options and then in the roll.
func (a *armed) wantOptionsAndRoll(t *testing.T, u *user, e *playv1.Encounter, attacker, target string, want darkRead) {
	t.Helper()
	e = a.passTo(t, e, attacker)
	tg, key := a.firstTarget(t, u, e, attacker, target)
	wantSources(t, attacker+" on "+target+", options", tg.GetRollMode(), tg.GetSources(), want)
	res, err := a.attack(t, u, e, attacker, key, target, inAppRoll)
	if err != nil {
		t.Fatalf("RollAttack(%s on %s): %v", attacker, target, err)
	}
	wantSources(t, attacker+" on "+target+", roll", res.GetRoll().GetMode(), res.GetRoll().GetSources(), want)
}

// darkFight is Toren, without a torch, between an orc, which has darkvision, and a bandit, which has none. With lit, the
// squares of the two are painted bright: Toren sees them and stays in the dark himself.
func darkFight(t *testing.T, lit bool) (*cave, *playv1.Encounter) {
	t.Helper()
	f := darkCave(t, newCave(t))
	if lit {
		f.paint(t, mapsv1.MapLayer_MAP_LAYER_LIGHT, int32(grid.Bright), &mapsv1.MapSquare{Col: 7, Row: 7}, &mapsv1.MapSquare{Col: 6, Row: 6})
	}
	return f.cave, f.bestiaryFight(t, false, beast{"Orc", "monster:orc", 7, 7}, beast{"Bandido", "monster:bandit", 6, 6})
}

func TestUnseen_AnNPCThatCannotSeeInTheDarkAttacksBadly(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		lit         bool
		orc, bandit darkRead
	}{
		"the characters see the creatures": {true, darkRead{mode: darkNormal}, darkRead{darkDis, []playv1.AdvantageSourceKind{unseenTarget}}},
		"nobody has a light": {
			false,
			darkRead{darkAdv, []playv1.AdvantageSourceKind{unseenAttacker}},
			darkRead{darkNormal, []playv1.AdvantageSourceKind{unseenAttacker, unseenTarget}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, e := darkFight(t, tc.lit)
			c.wantOptionsAndRoll(t, c.master, e, "Orc", "Toren", tc.orc)
			c.wantOptionsAndRoll(t, c.master, e, "Bandido", "Toren", tc.bandit)
		})
	}
}

// The player reads what rests on the creature's senses as "Outra fonte" (RN-10).
func TestUnseen_ACharacterAttacksWellAnNPCThatCannotSeeIt(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		target         string
		master, player darkRead
	}{
		"darkvision": {"Orc", darkRead{mode: darkNormal}, darkRead{mode: darkNormal}},
		"no darkvision": {
			"Bandido",
			darkRead{darkAdv, []playv1.AdvantageSourceKind{unseenAttacker}},
			darkRead{darkAdv, []playv1.AdvantageSourceKind{otherSource}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, e := darkFight(t, true)
			e = c.passTo(t, e, "Toren")
			tg, _ := c.firstTarget(t, c.master, e, "Toren", tc.target)
			wantSources(t, "the master", tg.GetRollMode(), tg.GetSources(), tc.master)
			c.wantOptionsAndRoll(t, c.caio, e, "Toren", tc.target, tc.player)
		})
	}
}

// A creature that is blinded, or a subject that is invisible, has its own source: the dark adds no second line.
func TestUnseen_TheDarkAddsNoSecondLineForTheSameCause(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		who, condition string
		kind           playv1.AdvantageSourceKind
	}{
		"blinded":   {"Bandido", "condition:blinded", playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_BLINDED_TARGET},
		"invisible": {"Toren", "condition:invisible", playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_INVISIBLE_ATTACKER},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, e := darkFight(t, false)
			c.setConditions(t, e, tc.who, tc.condition)
			e = c.passTo(t, e, "Toren")
			tg, _ := c.firstTarget(t, c.master, e, "Toren", "Bandido")
			if !carriesKind(tg.GetSources(), tc.kind) || carriesKind(tg.GetSources(), unseenAttacker) {
				t.Errorf("sources = %v, want %v and no %v", tg.GetSources(), tc.kind, unseenAttacker)
			}
		})
	}
}

// The Dodge of a target that cannot see its attacker gives nothing.
func TestUnseen_TheDodgeOfOneThatCannotSeeGivesNothing(t *testing.T) {
	t.Parallel()
	c, e := darkFight(t, true)
	c.dodge(t, e, "Bandido")
	e = c.passTo(t, e, "Toren")
	tg, _ := c.firstTarget(t, c.master, e, "Toren", "Bandido")
	wantSources(t, "a dodging bandit in the dark", tg.GetRollMode(), tg.GetSources(), darkRead{darkAdv, []playv1.AdvantageSourceKind{unseenAttacker}})
}

// darkness is a fight on a map without fog, with a Darkness at the column, on row 7, and the creature beside Toren.
func darkness(t *testing.T, key string, origin int32) (*cave, *playv1.Encounter) {
	t.Helper()
	return darknessOn(t, obscureCave(t), key, origin)
}

// darknessOn is darkness on the map of the cave.
func darknessOn(t *testing.T, c *cave, key string, origin int32) (*cave, *playv1.Encounter) {
	t.Helper()
	e := c.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: c.bestiaryNPC(t, key, "Vigia").GetId()}},
		npcRolls: []int{2},
		players:  map[string]int32{"Pensantus": 20, "Toren": 15, "Brisa": 1},
		reveal:   []string{"Vigia"},
		at:       map[string][2]int32{"Toren": {6, 7}, "Pensantus": {12, 7}, "Brisa": {3, 8}, "Vigia": {7, 7}},
	})
	c.mustCastArea(t, c.ana, "Pensantus", darknessKey, slotOfLevel(2), at(origin, 7), nil)
	return c, e
}

// On a map without fog a magical Darkness counts, whatever the light: darkvision does not see into it and Devil's Sight
// does. As on a fog map, a creature inside it sees out to what is lit.
func TestUnseen_DarknessCountsOnAMapWithoutFog(t *testing.T) {
	t.Parallel()
	nothing := darkRead{mode: darkNormal}
	hidden := darkRead{darkDis, []playv1.AdvantageSourceKind{unseenTarget}}
	for name, tc := range map[string]struct {
		key               string
		origin            int32
		master, hero, npc darkRead
	}{
		"darkvision, the character inside": {
			"monster:orc", 3,
			darkRead{darkAdv, []playv1.AdvantageSourceKind{unseenAttacker}},
			darkRead{darkAdv, []playv1.AdvantageSourceKind{otherSource}},
			hidden,
		},
		"darkvision, both inside": {
			"monster:orc", 7,
			darkRead{darkNormal, []playv1.AdvantageSourceKind{unseenAttacker, unseenTarget}},
			darkRead{darkNormal, []playv1.AdvantageSourceKind{unseenTarget, otherSource}},
			darkRead{darkNormal, []playv1.AdvantageSourceKind{unseenAttacker, unseenTarget}},
		},
		"devil's sight, the character inside": {"monster:imp", 3, nothing, nothing, nothing},
		"Darkness far away":                   {"monster:bandit", 20, nothing, nothing, nothing},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, e := darkness(t, tc.key, tc.origin)
			e = c.passTo(t, e, "Toren")
			tg, _ := c.firstTarget(t, c.master, e, "Toren", "Vigia")
			wantSources(t, "the master", tg.GetRollMode(), tg.GetSources(), tc.master)
			c.wantOptionsAndRoll(t, c.caio, e, "Toren", "Vigia", tc.hero)
			c.wantOptionsAndRoll(t, c.master, e, "Vigia", "Toren", tc.npc)
		})
	}
}

// An opportunity attack takes a creature that sees the mover, on a map without fog too.
func TestUnseen_NoOpportunityAttackIntoADarknessWithoutFog(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		key  string
		want []string
	}{
		"darkvision":    {key: "monster:orc"},
		"devil's sight": {key: "monster:imp", want: []string{"Vigia"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, e := darkness(t, tc.key, 3)
			c.passTo(t, e, "Toren")
			c.walkAway(t)
			c.wantOffered(t, name, tc.want...)
		})
	}
}
