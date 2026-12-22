package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/undotest"
)

// Snapshot scenarios (undoWatch) of three undos whose effect also shows in a later call.

// The master lays a Wall of Fire with the ogre standing where it burns, and the ogre takes the
// damage at once. The master undoes the cast.
func TestUndoOfACastWhoseWallHurtsAnNPCAtOnce(t *testing.T) {
	t.Parallel()
	c := wallCave(t)
	c.wallFight(t)
	w := newUndoWatch(t, c.armed)
	before := hitPointsOf(t, c.armed, "Ogro")
	var after int32

	w.run(t, "a Wall of Fire laid on an NPC", nil, func() {
		c.h.roller.queue(5, 5, 5, 5, 5, 5) // the ogre's Dexterity save, then 5d8
		if _, err := c.castArea(t, c.master, "Pensantus", wallOfFireKey, slotOfLevel(4), at(7, 8), nil, northWall(playv1.WallSide_WALL_SIDE_LEFT)); err != nil {
			t.Fatalf("CastSpell() as the master error = %v", err)
		}
		after = hitPointsOf(t, c.armed, "Ogro")
		if after >= before {
			t.Fatalf("the ogre has %d hit points after the cast, want fewer than %d", after, before)
		}
	})
	t.Logf("PROBE ogre hit points before the cast, after it, after the undo: %v", []int32{before, after, hitPointsOf(t, c.armed, "Ogro")})
}

// npcsBackAtALongRest are the NPCs the master's preview of a long rest names as recovering uses.
func npcsBackAtALongRest(t *testing.T, a *armed) []string {
	t.Helper()
	res, err := a.master.resource.GetRestPreview(t.Context(), connect.NewRequest(&playv1.GetRestPreviewRequest{CampaignId: a.campaignID, Kind: playv1.RestKind_REST_KIND_LONG}))
	if err != nil {
		t.Fatalf("GetRestPreview(long) error = %v", err)
	}
	var out []string
	for _, n := range res.Msg.GetNpcsBack() {
		out = append(out, n.GetName())
	}
	return out
}

// A hand-made Mage that has spent nothing casts Magic Missile with a slot, beside a hand-made
// Goblin that never casts. The master undoes the cast and previews a long rest.
func TestUndoOfACastThatSpentTheFirstSlotOfAHandMadeNPC(t *testing.T) {
	t.Parallel()
	a, mage := handMadeMage(t)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: mage}, {CharacterId: a.goblin.GetId()}}, npcRolls: []int{1, 1},
		players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 5},
		reveal:  []string{"Mago", "Goblin"},
		at:      map[string][2]int32{"Toren": {6, 5}, "Pensantus": {5, 5}, "Brisa": {5, 6}, "Mago": {7, 5}, "Goblin": {12, 8}},
	})
	e = a.passTo(t, e, "Mago")
	if got := a.storedUse(t, mage); got != "" {
		t.Fatalf("the NPC's count before the cast = %s, want none", got)
	}
	before := npcsBackAtALongRest(t, a)
	w := newUndoWatch(t, a)

	w.run(t, "the first slot a hand-made NPC spends", nil, func() {
		a.mustCast(t, a.master, e, "Mago", magicMissileSpell, slotOfLevel(1), []*playv1.SpellTarget{darts(a, t, "Toren", 3)}, noCastRoll)
		if got := a.storedUse(t, mage); got != `{"1": 1}` {
			t.Fatalf("the NPC's count after the cast = %s, want one slot", got)
		}
	})
	t.Logf("PROBE NPCs a long rest names before the cast: %q", before)
	t.Logf("PROBE NPCs a long rest names after the undo: %q", npcsBackAtALongRest(t, a))
	t.Logf("PROBE the Mage's stored count after the undo: %q", a.storedUse(t, mage))
}

// tallStance is the stance of stanceEffects that also raises the maximum hit points by 10.
func tallStance() []*rulesv1.TableEffect {
	return slices.Concat(stanceEffects("10", "dismiss"), []*rulesv1.TableEffect{
		{Type: "modifier", Target: "hp.max", Mode: "add", Value: "10", When: `active("postura")`},
	})
}

// storedHitPoints are the current hit points written for Toren, none when never set.
func (r *stanceRig) storedHitPoints(t *testing.T) []int32 {
	t.Helper()
	var out []int32
	rows, err := r.a.h.pool.Query(t.Context(), `SELECT hit_points_current FROM character_vitals WHERE character_id = $1 AND hit_points_current IS NOT NULL`, r.a.toren.GetId())
	if err != nil {
		t.Fatalf("Query(character_vitals) error = %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var hp int32
		if err := rows.Scan(&hp); err != nil {
			t.Fatalf("Scan() error = %v", err)
		}
		out = append(out, hp)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("character_vitals rows error = %v", err)
	}
	return out
}

// hitPointsOfToren are Toren's current and maximum hit points.
func (r *stanceRig) hitPointsOfToren(t *testing.T) [2]int32 {
	t.Helper()
	v := r.a.vitals(t, r.a.toren)
	return [2]int32{v.GetHitPointsCurrent(), v.GetHitPointsMax()}
}

// Toren, whose hit points were never set, takes a damage that the master undoes. Then a table state
// raises his maximum. A second Toren turns the state on with no damage and no undo.
func TestUndoOfDamageThatFirstSetTheHitPoints(t *testing.T) {
	t.Parallel()
	r := newStanceRig(t, tallStance())
	// Not newUndoWatch: it writes every character's hit points, and this case needs Toren's never set.
	w := &undoWatch{a: r.a, names: undotest.NewNames()}
	e := r.a.passTo(t, r.a.get(t, r.a.master), "Goblin")
	id := r.a.mustAttack(t, r.a.master, e, "Goblin", sword, "Toren", d20(20)).GetPendingDamage().GetId()
	r.a.h.roller.queue(1, 1)
	r.a.mustDamage(t, r.a.master, e, id, inAppDamage)
	if got := r.storedHitPoints(t); len(got) != 0 {
		t.Fatalf("Toren's stored hit points before the damage = %v, want never set", got)
	}
	before := r.hitPointsOfToren(t)

	w.run(t, "the first damage to a character", nil, func() {
		if _, err := r.a.settle(t, r.a.master, e, id, true); err != nil {
			t.Fatalf("ApplyPendingDamage() error = %v", err)
		}
		if got := r.hitPointsOfToren(t); got[0] >= before[0] || got[0] == 0 {
			t.Fatalf("Toren's hit points after the damage = %v, want hurt and standing (before %v)", got, before)
		}
	})
	t.Logf("PROBE current/max after the undo: %v, stored: %v", r.hitPointsOfToren(t), r.storedHitPoints(t))
	if _, err := r.a.settle(t, r.a.master, e, id, false); err != nil {
		t.Fatalf("discarding the damage error = %v", err)
	}
	r.a.passTo(t, r.a.get(t, r.a.master), "Toren")
	r.mustToggle(t, stanceName, false)
	t.Logf("PROBE current/max with the state on, after the damage and the undo: %v, stored: %v", r.hitPointsOfToren(t), r.storedHitPoints(t))

	control := newStanceRig(t, tallStance())
	control.mustToggle(t, stanceName, false)
	t.Logf("PROBE current/max with the state on, never damaged: %v, stored: %v", control.hitPointsOfToren(t), control.storedHitPoints(t))
}
