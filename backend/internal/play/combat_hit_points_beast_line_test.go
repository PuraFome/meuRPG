package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// beastLine is what the line of a correction says: the change, the current hit points and the beast they are of.
type beastLine struct {
	delta, after int32
	beast        string
	temporary    bool // the numbers are the temporary hit points'
}

// TestTheLineOfACorrectionInABeastForm: the numbers and the beast are the pool that was corrected, for the master
// and the druid's player; the other players read the line with neither.
func TestTheLineOfACorrectionInABeastForm(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		correct func(*testing.T, *shapers)
		want    beastLine
	}{
		{"an exact value of the hand", func(t *testing.T, s *shapers) { t.Helper(); s.hand(t, "Sálvia", actionsRestSetHP(2)) }, beastLine{-9, 2, wolfKey, false}},
		{"a damage that fells the beast", func(t *testing.T, s *shapers) { t.Helper(); s.hand(t, "Sálvia", damageHP(16)) }, beastLine{-11, 0, wolfKey, false}},
		{"temporary hit points alone", func(t *testing.T, s *shapers) { t.Helper(); s.hand(t, "Sálvia", onlyTempHP(6)) }, beastLine{3, 6, wolfKey, true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s, e := formWolfFight(t, 3)
			c.correct(t, s)
			for _, u := range []*user{s.master, s.bia} {
				s.wantNumbers(t, u, e, "Sálvia", c.want)
			}
			for _, u := range []*user{s.ana, s.caio} {
				s.wantNoNumbers(t, u, e, "Sálvia")
			}
		})
	}
}

func onlyTempHP(n int32) func(*playv1.AdjustCombatantHitPointsRequest) {
	return func(r *playv1.AdjustCombatantHitPointsRequest) { r.HitPointsTemporary = &n }
}

// TestTheLineOfACorrectionOfTemporaryHitPoints: the numbers are the temporary hit points' when the correction changed no
// others, and the line of who gets no number does not say which they were.
func TestTheLineOfACorrectionOfTemporaryHitPoints(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		correct func(*playv1.AdjustCombatantHitPointsRequest)
		temp    bool
		delta   int32
	}{
		{"a damage they take whole", damageHP(3), true, -3},
		{"a new number of them alone", onlyTempHP(9), true, 4},
		{"none left", onlyTempHP(0), true, -5},
		{"a damage past them: the hit points win", damageHP(7), false, -2},
		{"both typed at once: the hit points win", damageAndTempHP(6, 2), false, -1},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			a := newArmed(t)
			e := a.threeAndAGoblin(t)
			a.correct(t, a.toren, setTempHP(5))
			a.hand(t, "Toren", c.correct)
			after := a.vitals(t, a.toren).GetHitPointsCurrent()
			if c.temp {
				after = a.vitals(t, a.toren).GetHitPointsTemporary()
			}
			for _, u := range []*user{a.master, a.caio} {
				a.wantNumbers(t, u, e, "Toren", beastLine{c.delta, after, "", c.temp})
			}
			for _, u := range []*user{a.ana, a.bia} {
				a.wantNoNumbers(t, u, e, "Toren")
			}
		})
	}
}

func (a *armed) wantNumbers(t *testing.T, u *user, e *playv1.Encounter, label string, want beastLine) {
	t.Helper()
	line := a.correctionLineOf(t, u, e, label)
	got := beastLine{line.GetHitPointsDelta(), line.GetHitPointsAfter(), line.GetKey(), line.GetTemporaryPoints()}
	if got != want || line.HitPointsAfter == nil || (line.GetKeyNamePt() == "") != (want.beast == "") {
		t.Errorf("the line = %v, want %+v", line, want)
	}
}

func (a *armed) wantNoNumbers(t *testing.T, u *user, e *playv1.Encounter, label string) {
	t.Helper()
	line := a.correctionLineOf(t, u, e, label)
	if line.GetTemporaryPoints() || line.GetHitPointsDelta() != 0 || line.HitPointsAfter != nil || line.GetKey() != "" || line.GetKeyNamePt() != "" {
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
