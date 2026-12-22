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

// strikeCasterDown has the Goblin hit the caster, left with 1 hit point, and the master apply the damage: a player's character
// keeps its hit points in its vitals, which only an attack's damage or a correction changes while it fights.
func strikeCasterDown(t *testing.T, q *readiedAsk) {
	t.Helper()
	c := q.pens
	if q.caster.label == "Brisa" {
		c = q.bri
	}
	q.correct(t, c, hpIs(1))
	q.execSQL(t, `UPDATE combatants g SET grid_col = c.grid_col + 1, grid_row = c.grid_row FROM combatants c
		WHERE g.label = 'Goblin' AND c.id = $1`, q.id(t, q.caster.label))
	offTurn := q.get(t, q.master).GetCurrentCombatantId() != q.id(t, "Goblin")
	hit, err := q.attackAs(t, q.master, q.e, "Goblin", sword, q.caster.label, d20(19), offTurn)
	if err != nil {
		t.Fatalf("RollAttack(Goblin -> %s) error = %v", q.caster.label, err)
	}
	if w := q.windowOf(t, q.master, playv1.ReactionKind_REACTION_KIND_SHIELD); w != nil {
		q.mustAnswer(t, q.master, q.e, w.GetId(), passAnswer)
	}
	id := hit.GetPendingDamage().GetId()
	q.mustDamage(t, q.master, q.e, id, typedDamage(6))
	if _, err := q.settle(t, q.master, q.e, id, true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	if got := q.vitals(t, c).GetHitPointsCurrent(); got != 0 {
		t.Fatalf("the caster's hit points = %d, want 0", got)
	}
}

var casterLosses = []casterLoss{
	{"the master ends the concentration", false, func(t *testing.T, q *readiedAsk) {
		t.Helper()
		if _, err := q.conditions(t, q.master, q.e, q.caster.label, nil, false, true); err != nil {
			t.Fatalf("SetCombatantConditions(end the concentration) error = %v", err)
		}
	}},
	{"damage takes the caster to 0 hit points", true, strikeCasterDown},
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
