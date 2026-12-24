package play

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Flaming Sphere (SRD 5.1) keeps an area of one square, and asks the creatures that end their turn within 5 feet of it.
// These tests need the database (MEURPG_TEST_DATABASE_URL). The cave is the one of zones_test.go: Toren (5,7) is the
// caster, a druid of level 5 (save DC 14).

const flamingSphereKey = "spell:flaming-sphere"

// sphereCave is the cave with Toren a druid of level 5 who prepared Flaming Sphere and Moonbeam.
func sphereCave(t *testing.T) *cave {
	t.Helper()
	return newCaveOf(t, 9, []string{thunderwave}, func(a *armed) *charactersv1.Character {
		return a.caio.caster(t, a.campaignID, "Toren", "class:druid", "race:human", 5, abilities(12, 12, 14, 16, 10),
			nil, nil, nil, []string{flamingSphereKey, moonbeamKey})
	})
}

// sphereFight is the fight of the tests of the check: with a sphere at (13,7), 40 feet from Toren, the goblin at (14,7)
// is 5 feet from it, the ogre at (15,7) 10 feet and Pensantus at (9,7) 20 feet.
func (c *cave) sphereFight(t *testing.T) {
	t.Helper()
	c.zoneFight(t)
	c.mustMove(t, c.master, "Pensantus", 9, 7)
	c.mustMove(t, c.master, "Ogro", 15, 7)
	c.mustMove(t, c.master, "Goblin", 14, 7)
	c.toughen(t, "Ogro")
	c.toughen(t, "Goblin")
}

func (c *cave) castSphere(t *testing.T, slot, col, row int32) *playv1.CastSpellResponse {
	t.Helper()
	return c.mustCastArea(t, c.caio, "Toren", flamingSphereKey, slotOfLevel(slot), at(col, row), nil)
}

// squareKeys reads squares as sorted [col,row] pairs.
func squareKeys(sq []*playv1.SpellOrigin) [][2]int32 {
	out := [][2]int32{}
	for _, s := range sq {
		out = append(out, [2]int32{s.GetCol(), s.GetRow()})
	}
	slices.SortFunc(out, func(a, b [2]int32) int { return slices.Compare(a[:], b[:]) })
	return out
}

// around are the nine squares of the square and its neighbors, without the ones listed, as squareKeys reads them.
func around(col, row int32, without ...[2]int32) [][2]int32 {
	out := [][2]int32{}
	for dc := int32(-1); dc <= 1; dc++ {
		for dr := int32(-1); dr <= 1; dr++ {
			if sq := [2]int32{col + dc, row + dr}; !slices.Contains(without, sq) {
				out = append(out, sq)
			}
		}
	}
	return out
}

// openCorridor are the squares near a sphere at (13,7): rock closes the corridor's north side, so the row above is no part of it.
func openCorridor(without ...[2]int32) [][2]int32 {
	return around(13, 7, append(without, [2]int32{12, 6}, [2]int32{13, 6}, [2]int32{14, 6})...)
}

func (c *cave) wantIDs(t *testing.T, what string, got []string, labels ...string) {
	t.Helper()
	want := []string{}
	for _, l := range labels {
		want = append(want, c.id(t, l))
	}
	got = slices.Clone(got)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s = %v, want %v (%v)", what, got, want, labels)
	}
}

func (c *cave) endTurnNow(t *testing.T, u *user) {
	t.Helper()
	if _, err := c.endTurn(t, u, c.get(t, c.master), true); err != nil {
		t.Fatalf("EndTurn() error = %v", err)
	}
}

func (c *cave) wantHP(t *testing.T, label string, want int32) {
	t.Helper()
	if cur, _, _ := c.hp(t, label); cur != want {
		t.Errorf("%s has %d hit points, want %d", label, cur, want)
	}
}

// The cast on a free square leaves one zone of that square, with the open ones around it near, and hits nobody.
func TestFlamingSphereIsCastOnAFreeSquareAndHitsNobody(t *testing.T) {
	t.Parallel()
	c := sphereCave(t)
	c.zoneFight(t)
	c.mustMove(t, c.master, "Pensantus", 9, 7)
	c.mustMove(t, c.master, "Ogro", 15, 7)
	c.mustMove(t, c.master, "Goblin", 14, 7)
	res := c.castSphere(t, 2, 13, 7)
	c.hitsNobody(t, res, flamingSphereKey)
	c.wantHP(t, "Goblin", 7)
	z := c.oneZone(t, c.master, flamingSphereKey)
	if got := squareKeys(z.GetSquares()); !slices.Equal(got, [][2]int32{{13, 7}}) {
		t.Errorf("squares = %v, want the picked square alone", got)
	}
	if got := squareKeys(z.GetNearSquares()); !slices.Equal(got, openCorridor()) {
		t.Errorf("near squares = %v, want the open ones around (13,7)", got)
	}
	c.wantIDs(t, "near", z.GetNearIds(), "Goblin")
	c.wantIDs(t, "occupants", z.GetOccupantIds())
}

// The check of the issue: a creature that ends its turn 5 feet from the sphere saves for 2d6 of fire, half on a pass,
// and a die more for each slot above the 2nd. It is asked once for each turn end, and not when its turn starts.
func TestFlamingSphereBurnsWhoEndsItsTurnNearIt(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		slot  int32
		faces []int
		want  int32
	}{
		{"failed save", 2, []int{5, 2, 3}, 90 - 5},
		{"passed save", 2, []int{20, 2, 3}, 90 - 2},
		{"third-level slot", 3, []int{5, 1, 2, 3}, 90 - 6},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := sphereCave(t)
			c.sphereFight(t)
			c.castSphere(t, tt.slot, 13, 7)
			c.passTo(t, c.get(t, c.master), "Goblin")
			c.wantHP(t, "Goblin", 90)
			c.h.roller.queue(tt.faces...)
			c.endTurnNow(t, c.master)
			c.wantHP(t, "Goblin", tt.want)
			if got := c.zoneReasons(t, flamingSphereKey); !slices.Equal(got, []string{"zone_end"}) {
				t.Errorf("reasons = %v, want one zone_end", got)
			}
		})
	}
}

// The turn end asks again on the next round; a creature 10 feet away is never asked.
func TestFlamingSphereAsksOnEachTurnEndAndOnlyWhoIsNear(t *testing.T) {
	t.Parallel()
	c := sphereCave(t)
	c.sphereFight(t)
	c.castSphere(t, 2, 13, 7)
	for range 2 {
		c.passTo(t, c.get(t, c.master), "Goblin")
		c.h.roller.queue(5, 2, 3)
		c.endTurnNow(t, c.master)
	}
	c.wantHP(t, "Goblin", 90-10) // the ogre's turn ended between the goblin's two
	c.wantHP(t, "Ogro", 90)
	if got := c.reasonsCount(t, flamingSphereKey, zoneEndLine); got != 2 {
		t.Errorf("%d zone_end lines, want 2", got)
	}
}

// Walking by the sphere asks nothing: only where the turn ends counts.
func TestFlamingSphereAsksNobodyWhoWalksBy(t *testing.T) {
	t.Parallel()
	c := sphereCave(t)
	c.zoneFight(t) // the goblin stays far, so only the ogre's turn can ask
	c.mustMove(t, c.master, "Pensantus", 9, 7)
	c.mustMove(t, c.master, "Ogro", 15, 7)
	c.toughen(t, "Ogro")
	c.castSphere(t, 2, 13, 7)
	c.passTo(t, c.get(t, c.master), "Ogro")
	c.mustMove(t, c.master, "Ogro", 14, 8)
	c.wantHP(t, "Ogro", 90)
	c.mustMove(t, c.master, "Ogro", 18, 8)
	c.endTurnNow(t, c.master)
	c.wantHP(t, "Ogro", 90)
	if lines := c.zoneLines(t, c.master, flamingSphereKey); len(lines) != 0 {
		t.Errorf("lines = %v, want none", lines)
	}
	c.wantIDs(t, "near", c.oneZone(t, c.master, flamingSphereKey).GetNearIds())
}

// Nobody is spared: the caster who ends the turn beside its own sphere is asked, and the damage waits for the master.
func TestFlamingSphereAsksItsOwnCaster(t *testing.T) {
	t.Parallel()
	c := sphereCave(t)
	c.zoneFight(t)
	c.castSphere(t, 2, 4, 8) // open floor on every side, with Toren at (5,7)
	if got := squareKeys(c.oneZone(t, c.master, flamingSphereKey).GetNearSquares()); !slices.Equal(got, around(4, 8)) {
		t.Errorf("near squares = %v, want the nine around (4,8)", got)
	}
	if _, err := c.endTurnRaw(t, c.caio, c.get(t, c.master), true); err != nil { // endTurn would skip the question
		t.Fatalf("EndTurn() error = %v", err)
	}
	w := c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil {
		t.Fatal("Toren's player has no question: the turn ended beside the sphere")
	}
	if p := w.GetEffectSave(); p.GetZoneReason() != "zone_end" || p.GetAbility() != "dex" || !p.GetHalfOnSave() {
		t.Errorf("prompt = %v, want a Dexterity zone save at the turn end with half on a pass", p)
	}
	c.h.roller.queue(2, 3)
	if _, err := c.rollEffectSave(t, c.caio, c.get(t, c.master), w.GetId(), effectSaveFace(1)); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	var amount int32
	if err := c.h.pool.QueryRow(t.Context(), `SELECT amount FROM pending_damages WHERE target_id = $1 AND effect_source_key = $2`, c.id(t, "Toren"), flamingSphereKey).Scan(&amount); err != nil || amount != 5 {
		t.Errorf("pending damage = %d, %v, want 5", amount, err)
	}
}

// A wall between the sphere and a creature 5 feet away: the creature is not near. Walls on both sides of the diagonal
// close it.
func TestFlamingSphereIsNotNearThroughAWall(t *testing.T) {
	t.Parallel()
	c := sphereCave(t)
	c.sphereFight(t)
	c.terrain.addWalls(wsq(14, 7), wsq(13, 8))
	c.mustMove(t, c.master, "Goblin", 14, 8)
	c.castSphere(t, 2, 13, 7)
	z := c.oneZone(t, c.master, flamingSphereKey)
	if got, want := squareKeys(z.GetNearSquares()), openCorridor([2]int32{14, 7}, [2]int32{13, 8}, [2]int32{14, 8}); !slices.Equal(got, want) {
		t.Errorf("near squares = %v, want %v", got, want)
	}
	c.wantIDs(t, "near", z.GetNearIds())
	c.passTo(t, c.get(t, c.master), "Goblin")
	c.endTurnNow(t, c.master)
	c.wantHP(t, "Goblin", 90)
}

// The sphere ends with the concentration.
func TestFlamingSphereEndsWithTheConcentration(t *testing.T) {
	t.Parallel()
	c := sphereCave(t)
	c.zoneFight(t)
	c.castSphere(t, 2, 16, 7)
	c.nextTurnOf(t, "Toren")
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(18, 7), nil)
	if zs := zonesOf(c.get(t, c.master), flamingSphereKey); len(zs) != 0 {
		t.Errorf("spheres after another concentration = %v, want none", zs)
	}
}

// The sphere lasts a minute: ten rounds.
func TestFlamingSphereEndsAfterTenRounds(t *testing.T) {
	t.Parallel()
	c := sphereCave(t)
	c.zoneFight(t)
	c.castSphere(t, 2, 16, 7)
	for range 9 {
		c.nextTurnOf(t, "Toren")
	}
	if zs := zonesOf(c.get(t, c.master), flamingSphereKey); len(zs) != 1 || zs[0].GetRoundsLeft() != 1 {
		t.Fatalf("zones in round 10 = %v, want the sphere with one round left", zs)
	}
	c.nextTurnOf(t, "Toren")
	if zs := zonesOf(c.get(t, c.master), flamingSphereKey); len(zs) != 0 {
		t.Errorf("zones after ten rounds = %v, want none", zs)
	}
}

// The undo of the cast takes the sphere away and gives the slot back.
func TestFlamingSphereGoesWithTheUndoOfTheCast(t *testing.T) {
	t.Parallel()
	c := sphereCave(t)
	c.zoneFight(t)
	c.castSphere(t, 2, 16, 7)
	c.undoLast(t)
	if zs := c.get(t, c.master).GetZones(); len(zs) != 0 {
		t.Errorf("zones after the undo = %v, want none", zs)
	}
	if used := usedSlots(c.vitals(t, c.toren), 2); used != 0 {
		t.Errorf("slots used = %d, want 0", used)
	}
}

// A square held by a creature the caster's player sees is refused, to the cast and to the preview, for the master too,
// and nothing is spent. The caster's own square counts.
func TestFlamingSphereRefusesASquareASeenCreatureHolds(t *testing.T) {
	t.Parallel()
	c := sphereCave(t)
	c.zoneFight(t)
	for _, tt := range []struct {
		label    string
		col, row int32
	}{{"Ogro", 7, 7}, {"Toren", 5, 7}} {
		for _, u := range []*user{c.caio, c.master} {
			_, err := c.castArea(t, u, "Toren", flamingSphereKey, slotOfLevel(2), at(tt.col, tt.row), nil)
			b := wantBlockedBy(t, "CastSpell on "+tt.label, err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_SQUARE_OCCUPIED)
			c.wantIDs(t, "combatant_ids of the cast", b.GetCombatantIds(), tt.label)
			_, err = c.preview(t, u, "Toren", flamingSphereKey, slotOfLevel(2), at(tt.col, tt.row), nil)
			b = wantBlockedBy(t, "PreviewSpellArea on "+tt.label, err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_SQUARE_OCCUPIED)
			c.wantIDs(t, "combatant_ids of the preview", b.GetCombatantIds(), tt.label)
		}
	}
	if byLabel(t, c.get(t, c.master), "Toren").GetActionUsed() || usedSlots(c.vitals(t, c.toren), 2) != 0 {
		t.Error("a refused cast spent something")
	}
	if zs := c.get(t, c.master).GetZones(); len(zs) != 0 {
		t.Errorf("zones = %v, want none", zs)
	}
}

func TestFlamingSphereTakesTheSquareOfADefeatedCreature(t *testing.T) {
	t.Parallel()
	c := sphereCave(t)
	c.zoneFight(t)
	c.execSQL(t, `UPDATE combatants SET defeated = true, hp_current = 0 WHERE id = $1`, c.id(t, "Ogro"))
	c.castSphere(t, 2, 7, 7)
}

// A creature the caster's player does not see does not hold the square: the preview reads as over a free one, and the
// cast goes through, the master's too.
func TestFlamingSphereTakesAHiddenCreaturesSquareAsFree(t *testing.T) {
	t.Parallel()
	for name, master := range map[string]bool{"the player casts": false, "the master casts for the player": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := sphereCave(t)
			e := c.zoneFight(t)
			u := c.caio
			if master {
				u = c.master
			}
			c.setHidden(t, e, "Ogro")
			held := c.mustPreviewSphere(t, u, 7, 7)
			c.mustMove(t, c.master, "Ogro", 11, 7)
			free := c.mustPreviewSphere(t, u, 7, 7)
			if !proto.Equal(held, free) {
				t.Errorf("preview over a hidden creature = %v, over a free square = %v", held, free)
			}
			c.mustMove(t, c.master, "Ogro", 7, 7)
			res := c.mustCastArea(t, u, "Toren", flamingSphereKey, slotOfLevel(2), at(7, 7), nil)
			c.hitsNobody(t, res, flamingSphereKey)
			if got := squareKeys(c.oneZone(t, c.master, flamingSphereKey).GetSquares()); !slices.Equal(got, [][2]int32{{7, 7}}) {
				t.Errorf("squares = %v, want (7,7)", got)
			}
		})
	}
}

func (c *cave) mustPreviewSphere(t *testing.T, u *user, col, row int32) *playv1.PreviewSpellAreaResponse {
	t.Helper()
	res, err := c.preview(t, u, "Toren", flamingSphereKey, slotOfLevel(2), at(col, row), nil)
	if err != nil {
		t.Fatalf("PreviewSpellArea() error = %v", err)
	}
	return res
}
