package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/reach"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The table's melee spell cantrip, with the range of a ranged spell.
const tableNeedle = "spell:agulha-de-nanquim@mesa"

// newNeedleParty is Pensantus with Fire Bolt and the table's melee spell cantrip, next to Toren and Brisa.
func newNeedleParty(t *testing.T) *armed {
	t.Helper()
	return newArmedWith(t, func(a *armed) {
		needle := tableSpell("Agulha de Nanquim", 0, "class:wizard", rulesv1.SpellRangeKind_SPELL_RANGE_KIND_RANGED,
			tableTarget(rulesv1.TableSpellTargetKind_TABLE_SPELL_TARGET_KIND_CREATURE))
		needle.Attack = "melee"
		needle.Damage = []*rulesv1.TableSpellDamage{{DamageTypeKey: "damage-type:necrotic", Dice: "1d8", PerTier: "1d8"}}
		if _, err := a.master.table.CreateTableEntry(t.Context(), connect.NewRequest(&rulesv1.CreateTableEntryRequest{
			CampaignId: a.campaignID, Body: &rulesv1.CreateTableEntryRequest_TableSpell{TableSpell: needle},
		})); err != nil {
			t.Fatalf("CreateTableEntry() error = %v", err)
		}
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5,
			&rulesv1.AbilityScores{Strength: 16, Dexterity: 14, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}, []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8},
			nil, []string{fireBolt, tableNeedle}, []string{magicMissileSpell}, []string{magicMissileSpell})
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 16, Constitution: 14, Intelligence: 10, Wisdom: 16, Charisma: 8},
			[]string{maceKey}, []string{sacredFlame}, nil, []string{cureWounds})
	})
}

// A melee spell attack has no disadvantage for an enemy beside the attacker, whatever its reach; a ranged one has it.
// The melee line makes no opportunity attack.
func TestBeside_AMeleeSpellCantripHasNoRangedDisadvantage(t *testing.T) {
	t.Parallel()
	a := newNeedleParty(t)
	e := a.theatreCasters(t, 1)
	a.mustBeside(t, e, "Pensantus", "Goblin")
	opts := a.mustOptions(t, a.ana, e, "Pensantus")
	if tg := targetOf(opts, fireBolt, "Capitão Goblin"); !hasSource(tg, sourceHostile) || tg.GetRollMode() != rolledDisadvantage {
		t.Errorf("Fire Bolt's target = %v, want disadvantage for the Goblin beside", tg)
	}
	i := slices.IndexFunc(opts.GetAttackTargets(), func(at *playv1.AttackTargets) bool { return at.GetAttackKey() == tableNeedle })
	if i < 0 {
		t.Fatalf("no targets of the cantrip in %v", opts.GetAttackTargets())
	}
	if ds := opts.GetAttackTargets()[i].GetDistances(); len(ds) == 0 || ds[0].GetDistance() != playv1.AttackDistance_ATTACK_DISTANCE_IN_REACH {
		t.Errorf("the distances of the cantrip = %v, want in reach first", ds)
	}
	a.wantAttackMode(t, a.ana, e, "Pensantus", tableNeedle, "Capitão Goblin", rolledNormal)

	sheet, err := a.h.svc.roster.CombatSheet(t.Context(), nil, a.campaignID, a.pens.GetId())
	if err != nil {
		t.Fatalf("CombatSheet() error = %v", err)
	}
	j := slices.IndexFunc(sheet.Attacks, func(at link.Attack) bool { return at.Key == tableNeedle })
	if j < 0 || sheet.Attacks[j].SpellAttackType != "melee" || reach.Opportunity(sheet.Attacks[j]) {
		t.Errorf("the cantrip's line = %+v, want a melee spell attack that makes no opportunity attack", sheet.Attacks)
	}
}

// wantHostile checks, in what the master reads of the attack and then in its roll, whether the enemy beside counts.
func (a *armed) wantHostile(t *testing.T, e *playv1.Encounter, attacker, key, target string, want bool) {
	t.Helper()
	tg := targetOf(a.mustOptions(t, a.master, e, attacker), key, target)
	if tg == nil || hasSource(tg, sourceHostile) != want {
		t.Errorf("%s on %s = %v, want the enemy beside to count = %v", attacker, target, tg, want)
	}
	a.h.roller.queue(8, 9)
	roll := a.mustAttack(t, a.master, e, attacker, key, target, inAppRoll).GetRoll()
	if got := slices.ContainsFunc(roll.GetSources(), func(s *playv1.AdvantageSource) bool { return s.GetKind() == sourceHostile }); got != want {
		t.Errorf("the roll of %s on %s = %v, want the enemy beside to count = %v", attacker, target, roll, want)
	}
}

// Without a map, the enemy beside counts only if it sees the shooter: not an invisible one, nor a hider it has not
// noticed.
func TestBeside_AHostileThatCannotSeeTheShooterGivesNothing(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		setup func(t *testing.T, a *armed, e *playv1.Encounter)
		want  bool
	}{
		"it sees him": {setup: func(*testing.T, *armed, *playv1.Encounter) {}, want: true},
		"invisible": {setup: func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.setConditions(t, e, "Toren", "condition:invisible")
		}},
		"blinded": {setup: func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.setConditions(t, e, "Goblin", "condition:blinded")
		}},
		"a hider it has not noticed": {setup: func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.hidFrom(t, e, "Toren", "Goblin", false)
		}},
		"a hider it has noticed": {setup: func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.hidFrom(t, e, "Toren", "Goblin", true)
		}, want: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newBesideParty(t)
			e := a.theatreCasters(t, 1)
			a.passTo(t, e, "Toren")
			a.mustBeside(t, e, "Toren", "Goblin")
			tc.setup(t, a, e)
			a.wantHostile(t, e, "Toren", longbowKey, "Capitão Goblin", tc.want)
		})
	}
}

// On a fog map the enemy beside the shooter goes by its own darkvision and the light.
func TestUnseen_AHostileBesideTheShooterInTheDark(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		key       string
		lit, want bool
	}{
		"dark, no darkvision": {key: "monster:bandit"},
		"lit, no darkvision":  {key: "monster:bandit", lit: true, want: true},
		"dark, darkvision":    {key: "monster:orc", want: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := darkCave(t, newCave(t))
			if tc.lit {
				f.paint(t, mapsv1.MapLayer_MAP_LAYER_LIGHT, int32(grid.Bright), &mapsv1.MapSquare{Col: 4, Row: 8}, &mapsv1.MapSquare{Col: 5, Row: 8})
			}
			e := f.bestiaryFight(t, false, beast{"Vigia", tc.key, 4, 8}, beast{"Alvo", "monster:orc", 10, 8})
			e = f.passTo(t, e, "Pensantus")
			f.wantHostile(t, e, "Pensantus", fireBolt, "Alvo", tc.want)
		})
	}
}

// On a map without fog a cloud around the shooter keeps the enemy beside from seeing him.
func TestBeside_AHostileInACloudGivesNothing(t *testing.T) {
	t.Parallel()
	for name, cloud := range map[string]bool{"clear": false, "in a cloud": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := obscureCave(t)
			e := c.start(t, plan{
				npcs:     []*playv1.Participant{{CharacterId: c.ogre.GetId()}, {CharacterId: c.goblins.GetId()}},
				npcRolls: []int{2, 2},
				players:  map[string]int32{"Pensantus": 18, "Toren": 10, "Brisa": 5},
				reveal:   []string{"Ogro", "Goblin"},
				at:       map[string][2]int32{"Toren": {3, 7}, "Pensantus": {12, 7}, "Brisa": {3, 8}, "Ogro": {20, 7}, "Goblin": {13, 7}},
			})
			if cloud {
				c.mustCastArea(t, c.ana, "Pensantus", fogCloudKey, slotOfLevel(1), at(12, 7), nil)
				c.passTo(t, e, "Goblin")
				e = c.passTo(t, e, "Pensantus")
			}
			c.wantHostile(t, e, "Pensantus", fireBolt, "Ogro", !cloud)
		})
	}
}

// A frightened shooter beside an enemy has both reasons while it sees what it fears, and the enemy's alone when it does not.
func TestBeside_AFrightenedShooterHasBothReasons(t *testing.T) {
	t.Parallel()
	for name, sees := range map[string]bool{"the source in sight": true, "the source invisible": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newBesideParty(t)
			e := a.theatreCasters(t, 1)
			a.passTo(t, e, "Toren")
			a.mustBeside(t, e, "Toren", "Goblin")
			a.frightenedBy(t, e, "Toren", "Capitão Goblin")
			if !sees {
				a.setConditions(t, e, "Capitão Goblin", "condition:invisible")
			}
			tg := targetOf(a.mustOptions(t, a.master, e, "Toren"), longbowKey, "Goblin")
			a.h.roller.queue(8, 9)
			roll := a.mustAttack(t, a.master, e, "Toren", longbowKey, "Goblin", inAppRoll).GetRoll()
			wantHostileAndFear(t, "options", tg.GetSources(), sees)
			wantHostileAndFear(t, "roll", roll.GetSources(), sees)
			if tg.GetRollMode() != rolledDisadvantage || roll.GetMode() != rolledDisadvantage {
				t.Errorf("modes %v and %v, want disadvantage", tg.GetRollMode(), roll.GetMode())
			}
		})
	}
}

func wantHostileAndFear(t *testing.T, what string, sources []*playv1.AdvantageSource, fear bool) {
	t.Helper()
	hostile := slices.ContainsFunc(sources, func(s *playv1.AdvantageSource) bool { return s.GetKind() == sourceHostile })
	if feared := strings.Contains(sourceTextsOf(sources), "Amedrontado"); !hostile || feared != fear {
		t.Errorf("%s: sources %v, want the enemy beside, and the fear = %v", what, sources, fear)
	}
}
