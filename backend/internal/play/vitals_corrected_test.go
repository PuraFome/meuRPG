package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// correctedBy is what the master's stream says of the character's vitals during call: the `corrected` of each message, in order.
func (a *armed) correctedBy(t *testing.T, c *charactersv1.Character, call func()) []bool {
	t.Helper()
	a.h.hints.Settle(t)
	stream := listen(t, a.h, a.campaignID, a.master.id, true)
	call()
	var out []bool
	for _, ev := range stream.heard(t, a.h) {
		if v := ev.GetVitalsChanged(); v.GetVitals().GetCharacterId() == c.GetId() {
			out = append(out, v.GetCorrected())
		}
	}
	return out
}

func (a *armed) wantCorrected(t *testing.T, what string, c *charactersv1.Character, want bool, call func()) {
	t.Helper()
	if got := a.correctedBy(t, c, call); !slices.Equal(got, []bool{want}) {
		t.Errorf("%s: the messages say corrected = %v, want [%t]", what, got, want)
	}
}

// "Ajustar" says a correction when the hit points are not what they were, and its repeat says the same again (#1920).
func TestAdjustCharacterVitalsSaysACorrectionOfTheHitPoints(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	a.castersFight(t, 1)
	top := a.vitals(t, a.toren).GetHitPointsMax()
	for _, c := range []struct {
		what string
		who  *charactersv1.Character
		edit func(*playv1.AdjustCharacterVitalsRequest)
		want bool
	}{
		{"current hit points", a.toren, hpIs(top - 3), true},
		{"the same value again", a.toren, hpIs(top - 3), false},
		{"temporary hit points", a.toren, setTempHP(4), true},
		{"a hit die alone", a.toren, func(r *playv1.AdjustCharacterVitalsRequest) { r.HitDiceUsed = new(int32(1)) }, false},
		{"a spell slot alone", a.pens, func(r *playv1.AdjustCharacterVitalsRequest) {
			r.SpellSlotsUsed = []*playv1.SpellSlotsUsed{{Level: 1, Used: 1}}
		}, false},
	} {
		a.wantCorrected(t, c.what, c.who, c.want, func() { a.correct(t, c.who, c.edit) })
	}

	for _, c := range []struct {
		what string
		hp   int32
		want bool
	}{{"a correction and its repeat", top - 5, true}, {"no change and its repeat", top - 5, false}} {
		req := &playv1.AdjustCharacterVitalsRequest{
			CampaignId: a.campaignID, CharacterId: a.toren.GetId(), IdempotencyKey: newKey(),
			ExpectedRevision: a.master.revisionOf(t, a.campaignID, a.toren.GetId()), HitPointsCurrent: &c.hp,
		}
		for _, try := range []string{"first", "repeat"} {
			a.wantCorrected(t, c.what+", "+try, a.toren, c.want, func() {
				if _, err := a.master.play.AdjustCharacterVitals(t.Context(), connect.NewRequest(req)); err != nil {
					t.Fatalf("AdjustCharacterVitals() error = %v", err)
				}
			})
		}
	}
}

// "Dano/Cura" and "Valor exato" on a character in the fight say it too (#1920).
func TestAdjustCombatantHitPointsSaysACorrectionOfTheHitPoints(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	a.threeAndAGoblin(t)
	top := a.vitals(t, a.toren).GetHitPointsMax()
	for _, c := range []struct {
		what string
		edit func(*playv1.AdjustCombatantHitPointsRequest)
		want bool
	}{
		{"a damage", damageHP(5), true},
		{"a heal", healHP(1), true},
		{"an exact value", actionsRestSetHP(top - 1), true},
		{"the same value again", actionsRestSetHP(top - 1), false},
		{"temporary hit points", func(r *playv1.AdjustCombatantHitPointsRequest) { r.HitPointsTemporary = new(int32(4)) }, true},
		{"no damage", damageHP(0), false},
	} {
		a.wantCorrected(t, c.what, a.toren, c.want, func() { a.hand(t, "Toren", c.edit) })
	}
}

// What is not the master's hand is no correction: a damage of an attack, a cure by an ability (#1920).
func TestADamageAndACureByAnAbilityAreNoCorrection(t *testing.T) {
	t.Parallel()
	t.Run("a damage", func(t *testing.T) {
		t.Parallel()
		a := newArmed(t)
		e := a.threeAndAGoblin(t)
		e = a.passTo(t, e, "Goblin")
		res := a.mustAttack(t, a.master, e, "Goblin", sword, "Toren", d20(19))
		pd := wantHit(t, "the goblin's sword", res, hit)
		a.mustDamage(t, a.master, e, pd.GetId(), typedDamage(3))
		got := a.correctedBy(t, a.toren, func() {
			if _, err := a.settle(t, a.master, e, pd.GetId(), true); err != nil {
				t.Fatalf("ApplyPendingDamage() error = %v", err)
			}
		})
		if len(got) == 0 || slices.Contains(got, true) {
			t.Errorf("the messages say corrected = %v, want false", got)
		}
	})
	t.Run("a cure by an ability", func(t *testing.T) {
		t.Parallel()
		a := newCasters(t)
		e := a.castersFight(t, 1)
		a.correct(t, a.toren, hpIs(20))
		a.mustEndTurn(t, a.ana, e)
		a.h.roller.queue(6)
		got := a.correctedBy(t, a.toren, func() {
			if _, err := a.feature(t, a.caio, e, "Toren", secondWindKey, takeInApp); err != nil {
				t.Fatalf("TakeAction(second wind) error = %v", err)
			}
		})
		if len(got) == 0 || slices.Contains(got, true) {
			t.Errorf("the messages say corrected = %v, want false", got)
		}
	})
}
