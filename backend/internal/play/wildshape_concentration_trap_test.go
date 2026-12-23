package play

import (
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// A trap's damage outside a combat asks the Constitution save of a concentration, over the whole blow (SRD 5.1,
// "Concentration"), and a druid that falls unconscious is itself again whatever did it (SRD 5.1, Wild Shape). These need
// the database.

// waitingTrapDamage is a trap damage of amount points on who in the open session, waiting for the master.
func waitingTrapDamage(t *testing.T, a *armed, who *charactersv1.Character, amount int32) string {
	t.Helper()
	session := a.master.liveSession(t, a.campaignID).GetGameSession()
	d, err := a.h.svc.queries.InsertTrapDamage(t.Context(), playdb.InsertTrapDamageParams{
		GameSessionID: session.GetId(), TrapPointID: uuid.New().String(), FireID: uuid.New().String(), CharacterID: who.GetId(),
		DiceCount: 0, DiceSides: 0, DiceBonus: amount, DamageType: "damage-type:piercing", Faces: []int32{}, RollTotal: amount, Amount: amount, CreatedAt: time.Now(),
	})
	if err != nil {
		t.Fatalf("InsertTrapDamage() error = %v", err)
	}
	return d.ID
}

// applyTrap applies a waiting trap damage as the master, under the key.
func applyTrap(t *testing.T, a *armed, id, key string) *playv1.ApplyTrapDamageResponse {
	t.Helper()
	res, err := a.master.play.ApplyTrapDamage(t.Context(), connect.NewRequest(&playv1.ApplyTrapDamageRequest{CampaignId: a.campaignID, TrapDamageId: id, IdempotencyKey: key}))
	if err != nil {
		t.Fatalf("ApplyTrapDamage() error = %v", err)
	}
	return res.Msg
}

// barkedDruid is Sálvia concentrating on Barkskin outside a combat, with the id of the cast.
func barkedDruid(t *testing.T) (*armed, string) {
	t.Helper()
	a := newBarkSummoners(t)
	cast := a.mustCastOut(t, a.bia, a.bri, barkskinKey, slotOfLevel(2), false, []*charactersv1.Character{a.bri}).GetCast()
	return a, cast.GetId()
}

func TestATrapOutsideACombatRemindsTheConcentrationOfTheBeast(t *testing.T) {
	t.Parallel()
	a, cast := barkedDruid(t)
	a.mustAssume(t, a.bia, a.bri, wolfKey)
	id, key := waitingTrapDamage(t, a, a.bri, 6), newKey()
	res := applyTrap(t, a, id, key)
	if res.GetConcentrationDc() != 10 || res.GetConcentrationCastId() != cast {
		t.Errorf("6 damage to the wolf: DC %d on cast %q, want DC 10 on %q", res.GetConcentrationDc(), res.GetConcentrationCastId(), cast)
	}
	if again := applyTrap(t, a, id, key); again.GetConcentrationDc() != 0 || again.GetConcentrationCastId() != "" {
		t.Errorf("the retry answers %v, want no DC, as the retry of a correction does", again)
	}
}

func TestATrapOutsideACombatRemindsTheConcentrationInTheCastersOwnShape(t *testing.T) {
	t.Parallel()
	a, cast := barkedDruid(t)
	if res := applyTrap(t, a, waitingTrapDamage(t, a, a.bri, 24), newKey()); res.GetConcentrationDc() != 12 || res.GetConcentrationCastId() != cast {
		t.Errorf("24 damage: DC %d on cast %q, want DC 12 on %q", res.GetConcentrationDc(), res.GetConcentrationCastId(), cast)
	}
}

func TestATrapsDamageThatTemporaryHitPointsAbsorbCountsForTheConcentration(t *testing.T) {
	t.Parallel()
	a, _ := barkedDruid(t)
	a.correct(t, a.bri, func(r *playv1.AdjustCharacterVitalsRequest) { r.HitPointsTemporary = new(int32(10)) })
	if res := applyTrap(t, a, waitingTrapDamage(t, a, a.bri, 30), newKey()); res.GetConcentrationDc() != 15 {
		t.Errorf("30 damage, 10 of it on temporary hit points: DC %d, want 15", res.GetConcentrationDc())
	}
}

func TestATrapOutsideACombatThatDropsTheCasterEndsTheConcentration(t *testing.T) {
	t.Parallel()
	a, cast := barkedDruid(t)
	res := applyTrap(t, a, waitingTrapDamage(t, a, a.bri, 1000), newKey())
	if res.GetConcentrationDc() != 0 || res.GetConcentrationCastId() != cast {
		t.Errorf("0 hit points: DC %d on cast %q, want no DC on %q", res.GetConcentrationDc(), res.GetConcentrationCastId(), cast)
	}
	if c := a.castByID(t, a.master, cast); c.GetStatus() != playv1.OutsideCastStatus_OUTSIDE_CAST_STATUS_ENDED || c.GetEndReason() != playv1.OutsideCastEnd_OUTSIDE_CAST_END_CONCENTRATION {
		t.Errorf("Barkskin after 0 hit points = %v, want ended by concentration", c)
	}
}

func TestAHealAndACorrectionUpwardsAskNoConcentrationSave(t *testing.T) {
	t.Parallel()
	a, _ := barkedDruid(t)
	a.mustAssume(t, a.bia, a.bri, wolfKey)
	a.correct(t, a.bri, func(r *playv1.AdjustCharacterVitalsRequest) { r.WildShapeHitPointsCurrent = new(int32(3)) })
	up := a.adjustVitals(t, a.bri, func(r *playv1.AdjustCharacterVitalsRequest) {
		r.WildShapeHitPointsCurrent, r.HitPointsTemporary = new(int32(11)), new(int32(20))
	})
	if up.GetConcentrationDc() != 0 || up.GetConcentrationCastId() != "" {
		t.Errorf("a correction upwards answers %v, want no DC", up)
	}
}

// unconsciousRoad makes what gives Toren the Unconscious condition in a combat, and returns the action that does it: it is
// made before the combat begins.
type unconsciousRoad func(t *testing.T, r *trapRig) (apply func())

var unconsciousRoads = map[string]unconsciousRoad{
	"the master's list": func(t *testing.T, r *trapRig) func() {
		t.Helper()
		return func() { r.setConditions(t, r.get(t, r.master), "Toren", unconsciousC) }
	},
	"a trap": trapOfSleepingGas,
	"an effect": func(t *testing.T, r *trapRig) func() {
		t.Helper()
		return func() {
			if _, err := r.addEffect(t, r.get(t, r.master), unconsciousC, []string{"Toren"}, nil); err != nil {
				t.Fatalf("AddLastingEffect() error = %v", err)
			}
		}
	},
	"Sleep": func(t *testing.T, r *trapRig) func() {
		t.Helper()
		return func() {
			e := r.passTo(t, r.get(t, r.master), "Pensantus")
			r.h.roller.queue(8, 8, 8, 8, 8)
			r.mustCast(t, r.ana, e, "Pensantus", sleepSpell, slotOfLevel(1), r.at(t, "Toren"), poolInApp)
		}
	},
}

func trapOfSleepingGas(t *testing.T, r *trapRig) func() {
	t.Helper()
	p := r.trap(t, "Gás", 20, 12, manualTrap, func(s *mapsv1.TrapSpec) {
		s.Effect = &rulesv1.TrapEffect{Conditions: []*rulesv1.TrapCondition{{ConditionKey: unconsciousC}}}
	})
	return func() {
		t.Helper()
		if _, err := r.fireRaw(t, p, func(q *playv1.FireTrapRequest) { q.TargetIds = []string{r.id(t, "Toren")} }); err != nil {
			t.Fatalf("FireTrap() error = %v", err)
		}
	}
}

// The undo of the action that made a shaped druid unconscious gives back the conditions and no form, on every road: what
// the master's list gives back.
func TestUndoOfAnUnconsciousnessThatEndedTheFormGivesNoFormBack(t *testing.T) {
	t.Parallel()
	for name, road := range unconsciousRoads {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkUnconsciousUndo(t, name, road)
		})
	}
}

func checkUnconsciousUndo(t *testing.T, name string, road unconsciousRoad) {
	t.Helper()
	r := newTrapRigOn(t, newCaveOf(t, 5, []string{sleepSpell}, func(a *armed) *charactersv1.Character {
		return a.caio.caster(t, a.campaignID, "Toren", "class:druid", "race:human", 3, abilities(12, 12, 14, 16, 10), nil, nil, nil, []string{moonbeamKey})
	}))
	apply := road(t, r)
	r.fight(t)
	r.mustAssume(t, r.caio, r.toren, wolfKey)
	own := r.vitals(t, r.toren).GetHitPointsCurrent()
	apply()
	if w := r.vitals(t, r.toren).GetWildShape(); w != nil || !hasCondition(r.get(t, r.master), t, "Toren", unconsciousC) {
		t.Fatalf("after %s: form %v, want Toren unconscious in his own shape", name, w)
	}
	if n := r.armed.eventCount(t, eventWildShapeEnded); n != 1 {
		t.Errorf("wild_shape_ended events = %d, want 1", n)
	}
	r.armed.undoLast(t, r.get(t, r.master))
	view, v := r.get(t, r.master), r.vitals(t, r.toren)
	asleep, speed := hasCondition(view, t, "Toren", unconsciousC), byLabel(t, view, "Toren").GetSpeedFt()
	if asleep || v.GetWildShape() != nil || v.GetHitPointsCurrent() != own || speed != 30 {
		t.Errorf("after the undo of %s: unconscious %v, form %v, %d PV, %d ft; want awake, in his own shape, %d PV and 30 ft",
			name, asleep, v.GetWildShape(), v.GetHitPointsCurrent(), speed, own)
	}
}
