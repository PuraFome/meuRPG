package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Rules that meet in one fight: a druid in a beast form who concentrates and has temporary hit
// points (SRD 5.1, Wild Shape, "Temporary Hit Points", "Duration", Unconscious). These need the database.

// absorbedBlow hits the wolf for less than the temporary hit points: they alone pay, and the
// concentration save is asked.
func (s *shapers) absorbedBlow(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	full := s.pools(t).beast
	s.strikeSalvia(t, e, 3)
	if got, want := s.pools(t), (shapePools{2, full}); got != want {
		t.Errorf("after 3 damage (temporary, wolf) = %v, want %v", got, want)
	}
	if s.windowOf(t, s.bia, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE) == nil {
		t.Fatal("the blow asks Sálvia for no concentration save, want one")
	}
	s.keepAllConcentrations(t, e)
}

// wantDown checks the druid is at 0 hit points in her own shape, prone and not concentrating.
func (s *shapers) wantDown(t *testing.T) {
	t.Helper()
	v := s.vitals(t, s.bri)
	if v.GetWildShape() != nil || v.GetHitPointsCurrent() != 0 {
		t.Errorf("after the blow: form %v, %d hit points; want none and 0", v.GetWildShape(), v.GetHitPointsCurrent())
	}
	if got := byLabel(t, s.get(t, s.master), "Sálvia").GetConcentrationSpell(); got != "" {
		t.Errorf("at 0 hit points Sálvia still concentrates on %q, want none", got)
	}
	s.wantProne(t, "Sálvia", true)
}

func TestAConcentratingDruidInAFormTakesBlowsUntilSheFalls(t *testing.T) {
	t.Parallel()
	s, e := formWolfFight(t, 5)
	s.concentrate(t, "Sálvia", webSpell)
	s.correct(t, s.bri, hpIs(10))
	s.absorbedBlow(t, e)
	// 2 temporary, the wolf's 11 and her 10 are 23: 30 drops her without killing her.
	s.strikeSalvia(t, s.nextTurnOf(t, e, "Capitão Goblin"), 30)
	s.wantDown(t)
	s.correct(t, s.bri, hpIs(5))
	s.wantProne(t, "Sálvia", true)
}
