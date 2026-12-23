package play

import (
	"slices"
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// What of the creature holds its owner's end of turn, and what of a hidden creature its walk tells.

// A damage of the creature still to roll holds its owner's EndTurn.
func TestCannonCommandPendingDamageHoldsTheOwnersEndTurn(t *testing.T) {
	t.Parallel()
	c := newOrdered(t, false)
	res, err := c.shoot(t, c.ana, c.shotKey(t))
	if err != nil {
		t.Fatalf("shoot: %v", err)
	}
	if res.GetPendingDamage() == nil {
		t.Fatalf("no damage from the hit: %v", res)
	}
	_, err = c.endTurn(t, c.ana, c.get(t, c.master), false)
	wantBlockedBy(t, "EndTurn with the creature's damage to roll", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_PENDING_DAMAGE)
	if got := current(c.get(t, c.master)); got != cannonOwner {
		t.Errorf("current = %q, want %s", got, cannonOwner)
	}
}

// A saving throw the creature owes at the end of its turn opens when the owner's part ends and holds the turn as the
// owner's own does: nobody acts, and the next turn starts only at the answer.
func TestCannonCommandSaveAtTheEndHoldsTheOwnersTurn(t *testing.T) {
	t.Parallel()
	for name, who := range map[string]string{"the owner owes it": cannonOwner, "the creature owes it": "Canhão"} {
		t.Run(name, func(t *testing.T) {
			t.Helper()
			t.Parallel()
			c := newOrdered(t, false)
			c.mustAddEffect(t, c.e, "spell:hold-person", []string{who}, c.rounds(t, 3, cannonOwner))
			if _, err := c.endTurnRaw(t, c.ana, c.get(t, c.master), false); err != nil {
				t.Fatalf("EndTurn: %v", err)
			}
			w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
			if w == nil {
				t.Fatal("no saving throw window")
			}
			c.wantActing(t, "while the save is open", "")
			if _, err := c.rollEffectSave(t, c.master, c.e, w.GetId(), func(r *playv1.RollEffectSaveRequest) {
				r.Roll = &playv1.RollEffectSaveRequest_Skip{Skip: true}
			}); err != nil {
				t.Fatalf("RollEffectSave: %v", err)
			}
			if got := current(c.get(t, c.master)); got == "" || got == cannonOwner {
				t.Errorf("current after the answer = %q, want the next one", got)
			}
		})
	}
}

// wantActing fails unless the master reads this current combatant and, with none, nobody's part runs.
func (c *ordered) wantActing(t *testing.T, when, label string) {
	t.Helper()
	if got := current(c.get(t, c.master)); got != label {
		t.Errorf("current %s = %q, want %q", when, got, label)
	}
	var acting int
	if err := c.h.pool.QueryRow(t.Context(), `SELECT count(*) FROM combatants WHERE encounter_id = $1 AND turn_state = 'acting'`, c.e.GetId()).Scan(&acting); err != nil {
		t.Fatalf("count who acts: %v", err)
	}
	if label == "" && acting != 0 {
		t.Errorf("%d combatants act %s, want none", acting, when)
	}
}

// A hidden creature that stops the walk is not named, and the bonus action is spent only if the cannon moved.
func TestCannonCommandWalkIntoAHiddenCreatureDoesNotNameIt(t *testing.T) {
	t.Parallel()
	f := newCannoneers(t)
	f.summonBefore(t)
	p := f.cannonPlan(false)
	p.reveal = nil
	f.start(t, p)
	f.putCannon(t, cannonStartCol, cannonStartLine)
	f.put(t, "Goblin", 13, cannonStartLine)
	goblin := f.id(t, "Goblin")

	c := &cave{armed: f.armed}
	after, err := c.move(t, f.ana, "Canhão", 13, cannonStartLine)
	if err != nil && (strings.Contains(err.Error(), "Goblin") || strings.Contains(err.Error(), goblin)) {
		t.Errorf("the refusal names the hidden creature: %v", err)
	}
	if ids := seenLabels(after); slices.Contains(ids, "Goblin") {
		t.Errorf("the owner's answer lists the hidden creature: %v", ids)
	}
	for _, l := range f.log(t, f.ana, f.get(t, f.master)).GetRounds() {
		for _, en := range l.GetEntries() {
			if en.GetTargetLabel() == "Goblin" || en.GetActorLabel() == "Goblin" {
				t.Errorf("the owner's log names the hidden creature: %v", en)
			}
		}
	}
	got := f.stored(t)
	if moved := got.MovedDft > 0; got.OwnerBonus != moved || got.Commanded != moved {
		t.Errorf("stored = %+v: the order goes with the walk", got)
	}
}

func seenLabels(e *playv1.Encounter) []string {
	var out []string
	for _, c := range e.GetCombatants() {
		out = append(out, c.GetLabel())
	}
	return out
}
