package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A spell concentrated on in a combat is still concentrated on after the combat ends
// (SRD 5.1, "Duration", Concentration). These tests need the database.

const (
	barkskinKey = "spell:barkskin"
)

// newBlessParty has a cleric, Brisa, who prepared Bless and Shield of Faith.
func newBlessParty(t *testing.T) *armed {
	t.Helper()
	return newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 3, &rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt})
		a.bri = a.bia.castingHero(t, a.campaignID, "Brisa", classLevel("class:cleric", 3, "subclass:life"),
			abilities(10, 16, 14, 16, 8), []string{sacredFlame}, nil, []string{blessKey, shieldOfFaithKey}, "")
	})
}

// adjustVitals is the master's correction of a character's vitals, with the whole answer.
func (a *armed) adjustVitals(t *testing.T, c *charactersv1.Character, edit func(*playv1.AdjustCharacterVitalsRequest)) *playv1.AdjustCharacterVitalsResponse {
	t.Helper()
	req := &playv1.AdjustCharacterVitalsRequest{CampaignId: a.campaignID, CharacterId: c.GetId(), IdempotencyKey: newKey(), ExpectedRevision: a.master.revisionOf(t, a.campaignID, c.GetId())}
	edit(req)
	res, err := a.master.play.AdjustCharacterVitals(t.Context(), connect.NewRequest(req))
	if err != nil {
		t.Fatalf("AdjustCharacterVitals() error = %v", err)
	}
	return res.Msg
}

// blessedAndOut casts Bless in a combat on Toren and Pensantus and ends the combat.
func blessedAndOut(t *testing.T) *armed {
	t.Helper()
	a := newBlessParty(t)
	e := a.passTo(t, a.closeFight(t), "Brisa")
	a.mustCast(t, a.bia, e, "Brisa", blessKey, slotOfLevel(1), a.at(t, "Toren", "Pensantus"), noCastRoll)
	a.endCombat(t, e)
	a.wantBlessRows(t, "after the combat ends", 1)
	if t.Failed() {
		t.FailNow()
	}
	return a
}

// wantBlessRows checks how many Bless effects Toren and Pensantus each hold outside a combat.
func (a *armed) wantBlessRows(t *testing.T, when string, want int) {
	t.Helper()
	for _, c := range []*charactersv1.Character{a.toren, a.pens} {
		if n := a.effectRows(t, c.GetId(), blessKey); n != want {
			t.Errorf("%s: %s has %d Bless effects, want %d", when, c.GetName(), n, want)
		}
	}
}

// strikeBrisa has the attacker hit Brisa and the master apply 10 damage.
func (a *armed) strikeBrisa(t *testing.T, e *playv1.Encounter, attacker string) {
	t.Helper()
	e = a.passTo(t, e, attacker)
	res := a.mustAttack(t, a.master, e, attacker, sword, "Brisa", inAppRoll)
	id := res.GetPendingDamage().GetId()
	a.mustDamage(t, a.master, e, id, typedDamage(4))
	zeroHPApply(t, a, e, id, 10)
}

func TestConcentrationOutOfACombatEndsWithAnotherConcentrationSpell(t *testing.T) {
	t.Parallel()
	a := blessedAndOut(t)
	a.mustCastOut(t, a.bia, a.bri, shieldOfFaithKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren})
	a.wantBlessRows(t, "after Brisa casts Shield of Faith outside the combat", 0)
}

func TestConcentrationOutOfACombatAsksTheSaveOnLostHitPoints(t *testing.T) {
	t.Parallel()
	a := blessedAndOut(t)
	left := a.vitals(t, a.bri).GetHitPointsCurrent() - 12
	res := a.adjustVitals(t, a.bri, hpIs(left))
	if res.GetConcentrationDc() != 10 || res.GetConcentrationCastId() == "" {
		t.Errorf("after 12 hit points lost outside the combat: concentration DC %d on cast %q, want DC 10 on the Bless cast", res.GetConcentrationDc(), res.GetConcentrationCastId())
	}
}

func TestConcentrationOutOfACombatEndsAtZeroHitPoints(t *testing.T) {
	t.Parallel()
	a := blessedAndOut(t)
	a.correct(t, a.bri, hpIs(0))
	a.wantBlessRows(t, "after Brisa falls to 0 hit points outside the combat", 0)
}

func TestConcentrationIsCarriedIntoTheNextCombat(t *testing.T) {
	t.Parallel()
	a := blessedAndOut(t)
	e := a.closeFight(t)
	if got := byLabel(t, a.get(t, a.master), "Brisa").GetConcentrationSpell(); got != blessKey {
		t.Errorf("in the next combat Brisa concentrates on %q, want %q", got, blessKey)
	}
	a.strikeBrisa(t, e, "Goblin")
	if a.windowOf(t, a.bia, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE) == nil {
		t.Error("damage in the next combat asks Brisa for no concentration save, want one for Bless")
	}
}

// newBarkSummoners is newSummoners with a druid who also prepared Barkskin.
func newBarkSummoners(t *testing.T) *armed {
	t.Helper()
	return newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 9,
			abilities(10, 14, 12, 10, 8), nil, []string{fireBolt}, []string{magicMissileSpell}, []string{magicMissileSpell})
		a.bri = a.bia.caster(t, a.campaignID, "Sálvia", "class:druid", "race:human", 5,
			abilities(10, 12, 14, 16, 8), nil, nil, nil, []string{conjureAnimals, barkskinKey})
	})
}

func TestConcentrationOutOfACombatDismissesTheCombatSummon(t *testing.T) {
	t.Parallel()
	a := newBarkSummoners(t)
	e := a.toSalvia(t, a.summonersFight(t))
	if _, err := a.summonWolves(t, a.bia, e, 11); err != nil {
		t.Fatalf("CastSpell(Conjure Animals) error = %v", err)
	}
	a.endCombat(t, e)
	if n := len(a.mustCreatures(t, a.bia, a.bri)); n != 2 {
		t.Fatalf("after the combat Sálvia has %d creatures, want the 2 wolves", n)
	}
	a.mustCastOut(t, a.bia, a.bri, barkskinKey, slotOfLevel(2), false, []*charactersv1.Character{a.bri})
	if n := len(a.mustCreatures(t, a.bia, a.bri)); n != 0 {
		t.Errorf("after Barkskin Sálvia still has %d creatures, want the wolves dismissed", n)
		return
	}
	if ev := a.lastPayload(t, eventCreatureDismissed); ev["reason"] != "concentration" {
		t.Errorf("creature_dismissed = %v, want the reason \"concentration\"", ev)
	}
}
