package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A READIED window closes by itself when the held spell is lost (RN-31; SRD 5.1, "Ready" and "Concentration"): the question of the
// spell attack that was releasing it ends with it, the Inspiration it spent comes back once, and the caster's next roll is accepted.

// casterLoss ends the caster's held spell. down says it leaves the caster at 0 hit points.
type casterLoss struct {
	name string
	down bool
	lose func(t *testing.T, q *readiedAsk)
}

var casterLosses = []casterLoss{
	{"the master ends the concentration", false, func(t *testing.T, q *readiedAsk) {
		t.Helper()
		if _, err := q.conditions(t, q.master, q.e, q.caster.label, nil, false, true); err != nil {
			t.Fatalf("SetCombatantConditions(end the concentration) error = %v", err)
		}
	}},
	{"damage takes the caster to 0 hit points", true, func(t *testing.T, q *readiedAsk) {
		t.Helper()
		hp := byLabel(t, q.get(t, q.master), q.caster.label).GetHitPointsCurrent()
		if _, err := q.adjustHP(t, q.e, q.caster.label, damageHP(hp)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints(%s) error = %v", q.caster.label, err)
		}
	}},
	{"a correction takes the caster to 0 hit points", true, func(t *testing.T, q *readiedAsk) {
		t.Helper()
		c := q.pens
		if q.caster.label == "Brisa" {
			c = q.bri
		}
		q.correct(t, c, hpIs(0))
	}},
}

// wantCastersNextRoll makes the caster's next roll: a death save on their turn when down, else a group check.
func wantCastersNextRoll(t *testing.T, q *readiedAsk, down bool) {
	t.Helper()
	u := q.caster.player(q.armed)
	if down {
		e := q.passTo(t, q.e, q.caster.label)
		if _, err := q.deathSave(t, u, e, q.caster.label, deathFace(14)); err != nil {
			t.Errorf("the caster's death save error = %v, want it accepted", err)
		}
		return
	}
	check := q.mustRequestGroup(t, func(r *playv1.RequestGroupCheckRequest) { r.CharacterIds = []string{q.caster.characterID(q.armed)} })
	if _, err := q.rollGroup(t, u, check.GetId(), 9); err != nil {
		t.Errorf("the caster's next check error = %v, want it accepted", err)
	}
}

func TestAReadiedSpellQuestionEndsWhenItsWindowClosesByItself(t *testing.T) {
	t.Parallel()
	for _, c := range []readiedCaster{readiedCantrip, readiedBolt} {
		for _, loss := range casterLosses {
			t.Run(c.name+", "+loss.name, func(t *testing.T) {
				t.Parallel()
				q := askReadied(t, c)
				loss.lose(t, q)
				if q.readiedOpen(t, c.label) {
					t.Error("the READIED window is still open with the spell lost")
				}
				wantEndedOnce(t, q.party, q.holdID, true)
				wantCastersNextRoll(t, q, loss.down)
				wantMasterPassesTheTurn(t, q.armed, q.e)
			})
		}
	}
}
