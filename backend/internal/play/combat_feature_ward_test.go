package play

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// A feature's effect on a creature a ward protects (Protection from Evil and Good), or immune to the condition
// (#869). The attacker is made a fiend, a type the ward holds against. These tests need the database.

// fiendSheets reads one character's sheet as a fiend's.
type fiendSheets struct {
	CombatRoster
	id string
}

func (f fiendSheets) CombatSheet(ctx context.Context, tx pgx.Tx, campaignID, characterID string) (link.Sheet, error) {
	sheet, err := f.CombatRoster.CombatSheet(ctx, tx, campaignID, characterID)
	if characterID == f.id {
		sheet.Traits.CreatureType = "fiend"
	}
	return sheet, err
}

// wardedRiderFight has a fiend with the rider beside the warded creature of the other side, with Brisa, a cleric,
// casting the protection on it: Ragna on the Goblin, or, when npcAttacks, Orla, an enemy, on Ragna.
func wardedRiderFight(t *testing.T, effect *rulesv1.TableEffect, npcAttacks bool) (*armed, *playv1.Encounter) {
	t.Helper()
	var race string
	a := newArmedWith(t, func(a *armed) {
		race = riderRace(t, a, effect)
		a.toren = a.caio.hero(t, a.campaignID, "Ragna", "class:fighter", race, 5,
			abilities(16, 13, 14, 10, 10), []string{greataxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, abilities(10, 14, 12, 16, 10), nil, []string{fireBolt})
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3, weaponScores(), nil, nil, []string{protectionKey}, []string{protectionKey})
	})
	foe, fiend, target, beside := a.goblin, a.toren, "Goblin", int32(5)
	if npcAttacks {
		foe = a.featureNPC(t, race)
		fiend, target, beside = foe, "Ragna", 2
	}
	a.h.svc.roster = fiendSheets{CombatRoster: a.h.svc.roster, id: fiend.GetId()}
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: foe.GetId()}},
		npcRolls: []int{3},
		players:  map[string]int32{"Brisa": 18, "Ragna": 10, "Pensantus": 1},
		reveal:   []string{foe.GetName()},
		at:       map[string][2]int32{"Ragna": {3, 3}, foe.GetName(): {4, 3}, "Brisa": {beside, 3}, "Pensantus": {10, 8}},
	})
	e = a.ward(t, e, target)
	return a, e
}

// hitAndApply has the fiend hit the warded creature, with the two d20 of the ward's disadvantage, and whoever plays
// it apply the feature, the save failing. It answers the turn's encounter and who answered.
func (a *armed) hitAndApply(t *testing.T, e *playv1.Encounter, npcAttacks bool) (*playv1.Encounter, *user) {
	t.Helper()
	striker, attacker, target := a.caio, "Ragna", "Goblin"
	if npcAttacks {
		striker, attacker, target = a.master, "Orla", "Ragna"
	}
	e = a.passTo(t, e, attacker)
	res := a.mustAttack(t, striker, e, attacker, greataxe, target, twoD20(19))
	pd := wantHit(t, "the axe", res, hit)
	a.mustDamage(t, striker, e, pd.GetId(), typedDamage(2))
	if npcAttacks { // a character's damage waits for the master; an NPC's lands at once
		if _, err := a.settle(t, a.master, e, pd.GetId(), true); err != nil {
			t.Fatalf("ApplyPendingDamage() error = %v", err)
		}
	}
	a.h.roller.queue(1)
	if _, err := a.useFeature(t, striker, e, a.oneFeatureOffer(t, striker).GetId(), featureApply, nil); err != nil {
		t.Fatalf("UseHitRider(apply) error = %v", err)
	}
	return e, striker
}

// The ward keeps off charmed and frightened, conditions with no outward sign: the line says "no effect" to the
// master, who reads why, and to the player of the warded character, never to the others.
func TestAFeaturesEffectOnAWardedTargetHadNoEffect(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		condition        string
		save, npcAttacks bool
	}{
		"a character's hit, frightened with a save": {"condition:frightened", true, false},
		"a character's hit, charmed with no save":   {"condition:charmed", false, false},
		"an NPC's hit, charmed with a save":         {"condition:charmed", true, true},
		"an NPC's hit, frightened with no save":     {"condition:frightened", false, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			effect := proneOnHit(rules.ExtraDamageEachHit, func(e *rulesv1.TableEffect) { e.HitEffect.Conditions = []string{tc.condition} })
			if tc.save {
				riderSave(effect)
			}
			a, e := wardedRiderFight(t, effect, tc.npcAttacks)
			e, striker := a.hitAndApply(t, e, tc.npcAttacks)
			if rows := a.featureRows(t); len(rows) != 0 {
				t.Errorf("effects in force = %v, want none on a warded target", rows)
			}
			a.wantWardedLines(t, tc.npcAttacks)
			a.mustUndo(t, e)
			if got := a.featureOffers(t, striker); len(got) != 1 {
				t.Errorf("offers after the undo = %v, want the offer again", got)
			}
		})
	}
}

// wantWardedLines checks the line each reader has of the ward's refusal; own says Caio plays the warded creature.
func (a *armed) wantWardedLines(t *testing.T, own bool) {
	t.Helper()
	for who, want := range map[*user]struct {
		off bool
		why string
	}{a.master: {true, whyWarded}, a.caio: {own, ""}, a.ana: {false, ""}, a.bia: {false, ""}} {
		line := a.lastRiderLineOf(t, who)
		if line.GetNoEffect() != want.off || line.GetNoEffectReasonMaster() != want.why {
			t.Errorf("a reader has %v; want no effect %v, reason %q", line, want.off, want.why)
		}
	}
}

// The master reads why the immune target of a feature with a save passed; a player reads a passed save.
func TestAFeaturesEffectOnAnImmuneTargetWithASaveTellsTheMasterWhy(t *testing.T) {
	t.Parallel()
	a, e := effectMonsterFight(t, gelatinousKey, proneOnHit(rules.ExtraDamageEachHit, riderSave))
	a.hitFoe(t, e, "Alvo")
	a.h.roller.queue(1)
	a.answerFeature(t, e, featureApply, nil)
	if got := a.lastRiderLine(t).GetNoEffectPt(); got != whyImmune {
		t.Errorf("the master reads the reason %q, want %q", got, whyImmune)
	}
	if got := a.lastRiderLineOf(t, a.ana); got.GetNoEffectPt() != "" || got.GetNoEffect() {
		t.Errorf("a player reads %v, want a passed save", got)
	}
}
