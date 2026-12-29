package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// beastLine is what the line of a correction says: the change, the current hit points and the beast they are of.
type beastLine struct {
	delta, after int32
	beast        string
}

// TestTheLineOfACorrectionInABeastForm: the numbers and the beast are the pool that was corrected, for the master
// and the druid's player; the other players read the line with neither.
func TestTheLineOfACorrectionInABeastForm(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		correct func(*testing.T, *shapers)
		want    func(own int32) beastLine
	}{
		{"an exact value of the hand", func(t *testing.T, s *shapers) { t.Helper(); s.hand(t, "Sálvia", actionsRestSetHP(2)) }, func(int32) beastLine { return beastLine{-9, 2, wolfKey} }},
		{"a damage that fells the beast", func(t *testing.T, s *shapers) { t.Helper(); s.hand(t, "Sálvia", damageHP(16)) }, func(int32) beastLine { return beastLine{-11, 0, wolfKey} }},
		{"Ajustar on the beast", func(t *testing.T, s *shapers) {
			t.Helper()
			s.correct(t, s.bri, func(r *playv1.AdjustCharacterVitalsRequest) { r.WildShapeHitPointsCurrent = new(int32(2)) })
		}, func(int32) beastLine { return beastLine{-9, 2, wolfKey} }},
		{"Ajustar on the druid", func(t *testing.T, s *shapers) { t.Helper(); s.correct(t, s.bri, hpIs(3)) }, func(own int32) beastLine { return beastLine{delta: 3 - own, after: 3} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s, e := formWolfFight(t, 3)
			own := s.vitals(t, s.bri).GetHitPointsCurrent()
			c.correct(t, s)
			want := c.want(own)
			for _, u := range []*user{s.master, s.bia} {
				s.wantBeastLine(t, u, e, want)
			}
			for _, u := range []*user{s.ana, s.caio} {
				s.wantNoNumbers(t, u, e)
			}
		})
	}
}

func (a *armed) wantBeastLine(t *testing.T, u *user, e *playv1.Encounter, want beastLine) {
	t.Helper()
	line := a.correctionLineOf(t, u, e, "Sálvia")
	got := beastLine{line.GetHitPointsDelta(), line.GetHitPointsAfter(), line.GetKey()}
	if got != want || line.HitPointsAfter == nil || (line.GetKeyNamePt() == "") != (want.beast == "") {
		t.Errorf("the line = %v, want %+v", line, want)
	}
}

func (a *armed) wantNoNumbers(t *testing.T, u *user, e *playv1.Encounter) {
	t.Helper()
	line := a.correctionLineOf(t, u, e, "Sálvia")
	if line.GetHitPointsDelta() != 0 || line.HitPointsAfter != nil || line.GetKey() != "" || line.GetKeyNamePt() != "" {
		t.Errorf("another player reads %v", line)
	}
}

// correctionLineOf is the one line of a correction on the combatant in the log the user reads.
func (a *armed) correctionLineOf(t *testing.T, u *user, e *playv1.Encounter, label string) *playv1.CombatLogEntry {
	t.Helper()
	id := a.id(t, label)
	var lines []*playv1.CombatLogEntry
	for _, l := range a.logEntries(t, u, e) {
		if l.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_HIT_POINTS_ADJUSTED && l.GetTargetId() == id {
			lines = append(lines, l)
		}
	}
	if len(lines) != 1 {
		t.Fatalf("the lines of the correction = %v, want one", lines)
	}
	return lines[0]
}
