package play

import (
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// Wild Shape ends when the druid falls unconscious, and the beast's lost hit points are damage
// taken for concentration (SRD 5.1, Druid, Wild Shape; "Duration"). These need the database.

func TestAnUnconsciousConditionOutsideACombatEndsTheForm(t *testing.T) {
	t.Parallel()
	s := newShapers(t)
	s.mustAssume(t, s.bia, s.bri, wolfKey)
	s.rpcGive(t, unconsciousC, s.bri)
	if w := s.vitals(t, s.bri).GetWildShape(); w != nil {
		t.Errorf("the unconscious druid is still in the form %v, want her own shape", w)
	}
	if n := s.eventCount(t, eventWildShapeEnded); n != 1 {
		t.Errorf("wild_shape_ended events = %d, want 1", n)
	}
}

func TestDamageToTheBeastOutsideACombatRemindsTheConcentration(t *testing.T) {
	t.Parallel()
	a := newBarkSummoners(t)
	a.mustCastOut(t, a.bia, a.bri, barkskinKey, slotOfLevel(2), false, []*charactersv1.Character{a.bri})
	a.mustAssume(t, a.bia, a.bri, wolfKey)
	res := a.adjustVitals(t, a.bri, func(r *playv1.AdjustCharacterVitalsRequest) { r.WildShapeHitPointsCurrent = new(int32(4)) })
	if res.GetConcentrationDc() != 10 {
		t.Errorf("after the wolf goes from 11 to 4: concentration DC %d, want 10", res.GetConcentrationDc())
	}
}

func TestAnUnconsciousTrapInACombatEndsTheForm(t *testing.T) {
	t.Parallel()
	r := newTrapRigOn(t, druidCave(t))
	p := r.trap(t, "Gás", 20, 12, manualTrap, func(s *mapsv1.TrapSpec) {
		s.Effect = &rulesv1.TrapEffect{Conditions: []*rulesv1.TrapCondition{{ConditionKey: unconsciousC}}}
	})
	r.fight(t)
	r.mustAssume(t, r.caio, r.toren, wolfKey)
	toren := r.id(t, "Toren")
	if _, err := r.fireRaw(t, p, func(q *playv1.FireTrapRequest) { q.TargetIds = []string{toren} }); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
	if !hasCondition(r.get(t, r.master), t, "Toren", unconsciousC) {
		t.Fatal("the trap did not make Toren unconscious")
	}
	if w := r.vitals(t, r.toren).GetWildShape(); w != nil {
		t.Errorf("the unconscious druid is still in the form %v, want his own shape", w)
	}
}
