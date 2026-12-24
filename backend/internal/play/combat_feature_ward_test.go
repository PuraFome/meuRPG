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
// (#869). Ragna is made a fiend, a type the ward holds against. These tests need the database.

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

// wardedRiderFight is Ragna, a fiend with the rider, next to Pensantus, with Brisa, a cleric, beside him. Brisa casts
// the protection on Pensantus when warded; else Pensantus is immune by his feat.
func wardedRiderFight(t *testing.T, effect *rulesv1.TableEffect) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		race := riderRace(t, a, effect)
		a.toren = a.caio.hero(t, a.campaignID, "Ragna", "class:fighter", race, 5,
			abilities(16, 13, 14, 10, 10), []string{greataxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, abilities(10, 14, 12, 16, 10), nil, []string{fireBolt})
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3, weaponScores(), nil, nil, []string{protectionKey}, []string{protectionKey})
	})
	a.h.svc.roster = fiendSheets{CombatRoster: a.h.svc.roster, id: a.toren.GetId()}
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{3},
		players:  map[string]int32{"Brisa": 18, "Ragna": 10, "Pensantus": 1},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Ragna": {3, 3}, "Pensantus": {4, 3}, "Brisa": {5, 3}, "Goblin": {10, 8}},
	})
	e = a.ward(t, e, "Pensantus")
	return a, e
}

// hitAndApply has Ragna hit Pensantus and her player apply the feature, the save failing.
func (a *armed) hitAndApply(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	e = a.passTo(t, e, "Ragna")
	pd := a.hitFor(t, a.caio, e, "Ragna", greataxe, "Pensantus")
	a.mustDamage(t, a.caio, e, pd.GetId(), typedDamage(2))
	if _, err := a.settle(t, a.master, e, pd.GetId(), true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	a.h.roller.queue(1)
	if _, err := a.useFeature(t, a.caio, e, a.oneFeatureOffer(t, a.caio).GetId(), featureApply, nil); err != nil {
		t.Fatalf("UseHitRider(apply) error = %v", err)
	}
}

func TestAFeaturesEffectOnAWardedTargetHadNoEffect(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		condition string
		save      bool
		other     bool // another player reads the condition
	}{
		"prone, with a save":      {proneCond, true, true},
		"prone, with no save":     {proneCond, false, true},
		"frightened, with a save": {"condition:frightened", true, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			effect := proneOnHit(rules.ExtraDamageEachHit, func(e *rulesv1.TableEffect) { e.HitEffect.Conditions = []string{tc.condition} })
			if tc.save {
				riderSave(effect)
			}
			a, e := wardedRiderFight(t, effect)
			a.hitAndApply(t, e)
			if rows := a.featureRows(t); len(rows) != 0 {
				t.Errorf("effects in force = %v, want none on a warded target", rows)
			}
			a.wantWardedLines(t, tc.other)
			a.mustUndo(t, e)
			if got := a.featureOffers(t, a.caio); len(got) != 1 {
				t.Errorf("offers after the undo = %v, want the offer again", got)
			}
		})
	}
}

// wantWardedLines checks the line each reader has of the ward's refusal: seen says the other players read the condition.
func (a *armed) wantWardedLines(t *testing.T, seen bool) {
	t.Helper()
	for who, want := range map[*user]struct {
		off bool
		why string
	}{a.master: {true, whyWarded}, a.caio: {seen, ""}, a.ana: {true, ""}, a.bia: {seen, ""}} {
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
