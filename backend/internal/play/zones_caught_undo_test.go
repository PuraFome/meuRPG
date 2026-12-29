package play

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/undotest"
)

// The undo of an action that carried a creature into an area a spell keeps takes back what the area did because of
// it: the question, the answer, the damage, the effect, the mark and what the answer spent (RN-37). These tests need the
// database (MEURPG_TEST_DATABASE_URL).

// wantCaughtBack runs do, has the master undo the last action and checks the fight is as it was before do. An answered
// question stays as a record, so its row is left out; an open one is compared.
func (a *armed) wantCaughtBack(t *testing.T, name string, do func()) {
	t.Helper()
	w := newUndoWatch(t, a)
	before := w.picture(t)
	do()
	if len(difference(before, w.picture(t))) == 0 {
		t.Fatalf("%s changed nothing", name)
	}
	(&cave{armed: a}).undoLast(t)
	after := w.picture(t)
	left := slices.DeleteFunc(difference(before, after), func(l string) bool {
		row := pictureRow(undotest.PathOf(l))
		return strings.HasPrefix(row, "db/reaction_windows") && slices.Contains(after, row+".answered_at=set")
	})
	if len(left) != 0 {
		t.Errorf("%s: after the undo the combat differs from before by\n%s", name, strings.Join(left, "\n"))
	}
	if ws := a.windows(t, a.master); len(ws) != 0 {
		t.Errorf("%s: after the undo the master reads the questions %v", name, ws)
	}
}

// ogreWalksIntoTheBeam has Toren lay Moonbeam at (10,7) and the ogre, on its turn, ready to walk into it.
func ogreWalksIntoTheBeam(t *testing.T) *cave {
	t.Helper()
	c := druidCave(t)
	e := c.zoneFight(t)
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(10, 7), nil)
	c.passTo(t, e, "Ogro")
	return c
}

func TestUndoOfAWalkTakesWhatAnAreaDidToAServerRolledCreature(t *testing.T) {
	t.Parallel()
	c := ogreWalksIntoTheBeam(t)
	walk := func() {
		c.h.roller.queue(1, 5, 5)
		c.mustMove(t, c.master, "Ogro", 10, 7)
	}
	c.wantCaughtBack(t, "a walk into Moonbeam", walk)
	walk() // the mark went back: the same walk catches again
	if cur, _, _ := c.hp(t, "Ogro"); cur != 59-10 {
		t.Errorf("the ogre's hit points after walking again = %d, want 49", cur)
	}
}

func TestUndoOfAWalkIsRefusedAfterTheHitPointsChanged(t *testing.T) {
	t.Parallel()
	c := ogreWalksIntoTheBeam(t)
	c.h.roller.queue(1, 5, 5)
	e := c.mustMove(t, c.master, "Ogro", 10, 7)
	c.execSQL(t, `UPDATE combatants SET hp_current = 3 WHERE id = $1`, c.id(t, "Ogro"))
	last := c.log(t, c.master, e).GetUndoableEventId()
	if last == "" {
		t.Fatal("nothing to undo after the walk")
	}
	wantEncounterBlocked(t, c.undo(t, c.master, e, last), playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_UNDO_TARGET_CHANGED)
}

func TestAWalkStoredWithoutWhatItsAreaDidIsNotUndone(t *testing.T) {
	t.Parallel()
	c := ogreWalksIntoTheBeam(t)
	c.h.roller.queue(1, 5, 5)
	e := c.mustMove(t, c.master, "Ogro", 10, 7)
	c.execSQL(t, `UPDATE session_events SET payload = payload - 'zone_move' - 'by_zone_move'`)
	if got := c.log(t, c.master, e).GetUndoableEventId(); got != "" {
		t.Errorf("the undoable event = %q, want none", got)
	}
}

func TestUndoOfAWalkThatAWebCaughtAPlayerOn(t *testing.T) {
	t.Parallel()
	for name, face := range map[string]int32{"the question open": 0, "held by the web": 1, "saved": 20} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, e := webWalkCave(t)
			c.thinWeb(t)
			c.passTo(t, e, "Toren")
			c.wantCaughtBack(t, name, func() {
				c.walk(t, c.caio, "Toren", 17, 7)
				if face > 0 {
					c.rollTorenSave(t, face)
				}
			})
			c.walk(t, c.caio, "Toren", 17, 7)
			if c.torenSave(t) == nil {
				t.Error("after the undo the same walk asks no save")
			}
		})
	}
}

func TestUndoOfAWalkGivesBackTheInspirationTheSaveSpent(t *testing.T) {
	t.Parallel()
	c, e := webWalkCave(t)
	c.thinWeb(t)
	c.passTo(t, e, "Toren")
	c.grantInspiration(t, c.toren.GetId())
	c.execSQL(t, `UPDATE character_favor SET granted_by_user_id = NULL`) // the undo of a spent Inspiration names no giver
	c.wantCaughtBack(t, "a save with Inspiration", func() {
		c.walk(t, c.caio, "Toren", 17, 7)
		c.h.roller.queue(3, 4)
		if _, err := c.rollEffectSave(t, c.caio, c.get(t, c.master), c.torenSave(t).GetId(), func(r *playv1.RollEffectSaveRequest) {
			r.Roll, r.SpendFavor = &playv1.RollEffectSaveRequest_RollInApp{RollInApp: true}, true
		}); err != nil {
			t.Fatalf("RollEffectSave() error = %v", err)
		}
	})
}

func TestAWalkWhoseQuestionWasStoredBeforeItsAnswerClosesTheChain(t *testing.T) {
	t.Parallel()
	c, e := webWalkCave(t)
	c.thinWeb(t)
	c.passTo(t, e, "Toren")
	c.walk(t, c.caio, "Toren", 17, 7)
	c.execSQL(t, `UPDATE reaction_windows SET trigger = trigger - 'zone_undo'`)
	c.rollTorenSave(t, 1)
	if got := c.log(t, c.master, c.get(t, c.master)).GetUndoableEventId(); got != "" {
		t.Errorf("the undoable event = %q, want none", got)
	}
}

func TestUndoOfAWalkTakesItsDamageAfterTheDamagesOwnUndo(t *testing.T) {
	t.Parallel()
	c := pensantusBesideTheBeam(t)
	c.wantCaughtBack(t, "a player's damage applied and undone", func() {
		c.walk(t, c.ana, "Pensantus", 14, 7)
		c.h.roller.queue(5, 5)
		c.rollTorenOrPensantusSave(t, c.ana, 1)
		c.applyTheOpenDamage(t)
		c.undoLast(t)
	})
}

func TestUndoOfAWalkTakesTheDamageItsAnswerLeftWaiting(t *testing.T) {
	t.Parallel()
	c := pensantusBesideTheBeam(t)
	c.wantCaughtBack(t, "a save that left a player's damage waiting", func() {
		c.walk(t, c.ana, "Pensantus", 14, 7)
		c.h.roller.queue(5, 5)
		c.rollTorenOrPensantusSave(t, c.ana, 1)
	})
}

// pensantusBesideTheBeam has Toren lay Moonbeam at (14,7) and Pensantus, on his turn, two squares from it.
func pensantusBesideTheBeam(t *testing.T) *cave {
	t.Helper()
	c := druidCave(t)
	e := c.zoneFight(t)
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(14, 7), nil)
	c.passTo(t, e, "Pensantus")
	return c
}

// rollTorenOrPensantusSave answers the player's question with the face.
func (c *cave) rollTorenOrPensantusSave(t *testing.T, u *user, face int32) {
	t.Helper()
	w := c.windowOf(t, u, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil {
		t.Fatal("the player is asked no save")
	}
	if _, err := c.rollEffectSave(t, u, c.get(t, c.master), w.GetId(), effectSaveFace(face)); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
}

// applyTheOpenDamage applies Pensantus's damage that waits for the master.
func (c *cave) applyTheOpenDamage(t *testing.T) {
	t.Helper()
	var id string
	if err := c.h.pool.QueryRow(t.Context(), `SELECT id FROM pending_damages WHERE target_id = $1`, c.id(t, "Pensantus")).Scan(&id); err != nil {
		t.Fatalf("read the damage of Pensantus: %v", err)
	}
	if _, err := c.settle(t, c.master, c.get(t, c.master), id, true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
}

func TestUndoOfAWalkGivesBackTheLegendaryResistance(t *testing.T) {
	t.Parallel()
	c := druidCave(t)
	c.lichFight(t)
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(12, 7), nil)
	c.declineCounterspell(t)
	c.passTo(t, c.get(t, c.master), "Lich")
	for name, answered := range map[string]bool{"the question open": false, "the trait used": true} {
		c.wantCaughtBack(t, name, func() {
			c.mustMove(t, c.master, "Lich", 12, 7)
			if answered {
				c.h.roller.queue(5, 5)
				w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
				if _, err := c.answerBoss(t, w, 1, true); err != nil {
					t.Fatalf("RollEffectSave() error = %v", err)
				}
			}
		})
		if got := c.lichSpent(t); got != 0 {
			t.Errorf("%s: the lich spent %d uses after the undo, want 0", name, got)
		}
	}
}

func TestUndoOfAWalkGivesBackTheConcentrationTheSaveEnded(t *testing.T) {
	t.Parallel()
	c := druidCave(t)
	c.lichFight(t)
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(12, 7), nil)
	c.declineCounterspell(t)
	c.passTo(t, c.get(t, c.master), "Lich")
	c.execSQL(t, `UPDATE combatants SET hp_current = 1, concentration_spell = $2 WHERE id = $1`, c.id(t, "Lich"), blessKey)
	c.wantCaughtBack(t, "a failed save that defeats the lich", func() {
		c.mustMove(t, c.master, "Lich", 12, 7)
		c.h.roller.queue(5, 5)
		w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
		if _, err := c.answerBoss(t, w, 1, false); err != nil {
			t.Fatalf("RollEffectSave() error = %v", err)
		}
	})
}

func TestUndoOfAPushIntoABeam(t *testing.T) {
	t.Parallel()
	c := druidCave(t)
	e := c.zoneFight(t)
	c.mustMove(t, c.master, "Pensantus", 13, 7)
	c.mustMove(t, c.master, "Ogro", 11, 7)
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(9, 7), nil)
	c.passTo(t, e, "Pensantus")
	c.wantCaughtBack(t, "a push into Moonbeam", func() {
		c.h.roller.queue(1, 5, 5, 5)
		if _, err := c.castArea(t, c.ana, "Pensantus", thunderwave, slotOfLevel(1), nil, toward(-1, 0)); err != nil {
			t.Fatalf("CastSpell(Thunderwave) error = %v", err)
		}
	})
}

func TestUndoOfAMountIntoAnArea(t *testing.T) {
	t.Parallel()
	c := zoneCave(t)
	e := c.zoneFight(t)
	c.mustMove(t, c.master, "Ogro", 8, 7) // its first column is in the aura to be
	c.mustMove(t, c.master, "Goblin", 10, 7)
	c.castSpiritGuardians(t, 3)
	c.passTo(t, e, "Goblin")
	c.wantCaughtBack(t, "a mount into Spirit Guardians", func() {
		c.h.roller.queue(5, 4, 4, 4)
		c.mustMount(t, c.master, "Goblin", "Ogro")
	})
}

// A trap that fires after the walk's catch keeps only its own: its undo leaves what the area did, which the walk's takes.
// A creature of the master's sets off no trap, so a player's character walks: into the beam, then onto the pit.
func TestUndoOfATrapThenOfTheWalkThatAnAreaCaught(t *testing.T) {
	t.Parallel()
	c := druidCave(t)
	r := newTrapRigOn(t, c)
	r.trap(t, "Fosso", 16, 7, pit("1d6"), func(s *mapsv1.TrapSpec) { s.NoticeDc = 25 })
	e := c.zoneFight(t)
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(14, 7), nil)
	c.passTo(t, e, "Pensantus")
	w := newUndoWatch(t, c.armed)
	before := w.picture(t)
	c.h.roller.queue(4)
	c.walk(t, c.ana, "Pensantus", 16, 7)
	damages := func() int {
		return c.countOf(t, `SELECT count(*) FROM pending_damages WHERE target_id = $1`, c.id(t, "Pensantus"))
	}
	asked := func() bool { return c.windowOf(t, c.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) != nil }
	if !asked() || damages() != 1 {
		t.Fatalf("the walk: a save asked = %v with %d damages, want the beam's save and the pit's damage", asked(), damages())
	}
	c.undoLast(t) // the trap
	if !asked() || damages() != 0 {
		t.Errorf("after the trap's undo: a save asked = %v with %d damages, want the save alone", asked(), damages())
	}
	c.undoLast(t) // the walk
	if diff := difference(before, w.picture(t)); len(diff) != 0 {
		t.Errorf("after both undos the combat differs from before by\n%s", strings.Join(diff, "\n"))
	}
}

func TestUndoOfTheWalkOfACasterWhoseAreaReachesNobody(t *testing.T) {
	t.Parallel()
	c := zoneCave(t)
	c.zoneFight(t)
	c.mustMove(t, c.master, "Ogro", 16, 7)
	c.castSpiritGuardians(t, 3)
	c.wantCaughtBack(t, "the walk of the caster alone", func() { c.mustMove(t, c.caio, "Toren", 8, 7) })
}

// The spikes lay their damage on the first steps and the beam takes the shot on a later one: the undo takes both.
func TestUndoOfAWalkThroughSpikesIntoABeam(t *testing.T) {
	t.Parallel()
	var shaman *charactersv1.Character
	c := newCaveOf(t, 9, []string{spikeGrowthKey}, func(a *armed) *charactersv1.Character {
		shaman = a.master.fullCasterNPC(t, a.campaignID, shamanLabel, []string{moonbeamKey})
		return a.caio.caster(t, a.campaignID, "Toren", "class:druid", "race:human", 7, abilities(12, 12, 14, 16, 10),
			nil, nil, nil, []string{spikeGrowthKey})
	})
	z := &zoneBack{cave: c}
	z.begin(t, shaman)
	z.castBeam(t, z.master, shamanLabel, 15, 7)
	z.passTo(t, z.get(t, z.master), "Toren")
	z.mustCastArea(t, z.caio, "Toren", spikeGrowthKey, slotOfLevel(2), at(14, 7), nil)
	z.passTo(t, z.get(t, z.master), "Goblin")
	z.mustMove(t, z.master, "Goblin", 18, 7) // a placement: it travels nowhere
	z.wantCaughtBack(t, "a walk through the spikes into the beam", func() {
		z.h.roller.queue(1, 1, 1)
		z.walkGoblin(t)
	})
}

func TestUndoOfAPushIntoAnAura(t *testing.T) {
	t.Parallel()
	c := zoneCave(t)
	e := c.zoneFight(t)
	c.mustMove(t, c.master, "Pensantus", 13, 7)
	c.mustMove(t, c.master, "Ogro", 11, 7)
	c.mustMove(t, c.caio, "Toren", 7, 7)
	c.castSpiritGuardians(t, 3)
	c.passTo(t, e, "Pensantus")
	c.wantCaughtBack(t, "a push into Spirit Guardians", func() {
		c.h.roller.queue(1, 5, 4, 4, 4)
		if _, err := c.castArea(t, c.ana, "Pensantus", thunderwave, slotOfLevel(1), nil, toward(-1, 0)); err != nil {
			t.Fatalf("CastSpell(Thunderwave) error = %v", err)
		}
	})
}

func TestUndoOfADismountIntoAnArea(t *testing.T) {
	t.Parallel()
	c := zoneCave(t)
	e := c.zoneFight(t)
	c.mustMove(t, c.master, "Ogro", 9, 7)
	c.sitOn(t, "Goblin", "Ogro")
	c.castSpiritGuardians(t, 3)
	c.passTo(t, e, "Goblin")
	c.wantCaughtBack(t, "a dismount into Spirit Guardians", func() {
		c.h.roller.queue(5, 4, 4, 4)
		if _, err := c.dismountAs(t, c.master, "Goblin", 8, 7); err != nil {
			t.Fatalf("DismountCombatant() error = %v", err)
		}
	})
}

func TestUndoOfTheWalkOfACasterWhoseAreaReachesACreature(t *testing.T) {
	t.Parallel()
	c := zoneCave(t)
	c.zoneFight(t)
	c.mustMove(t, c.master, "Ogro", 10, 7) // outside the aura, which ends on column 8
	c.castSpiritGuardians(t, 3)
	c.wantCaughtBack(t, "the walk of the caster", func() {
		c.h.roller.queue(5, 4, 4, 4)
		c.mustMove(t, c.caio, "Toren", 8, 7)
	})
}

func TestUndoOfATeleportIntoAWeb(t *testing.T) {
	t.Parallel()
	c, _ := webWalkCave(t)
	c.nextTurnOf(t, "Pensantus") // the web took the turn's action: the bonus action spell goes on a later one
	c.wantCaughtBack(t, "Misty Step into a web", func() {
		if _, err := c.misty(t, c.ana, at(16, 7)); err != nil {
			t.Fatalf("CastSpell(Misty Step) error = %v", err)
		}
	})
}

// wallAndShaman is a wizard of level 9 and a druid NPC, the Xamã, who keeps Moonbeam and has 1 hit point.
func wallAndShaman(t *testing.T) (*zoneBack, *playv1.Encounter) {
	t.Helper()
	var shaman *charactersv1.Character
	c := newCaveOf(t, 9, []string{wallOfFireKey}, func(a *armed) *charactersv1.Character {
		shaman = a.master.fullCasterNPC(t, a.campaignID, shamanLabel, []string{moonbeamKey})
		return a.caio.druidBarbarian(t, a.campaignID, []string{moonbeamKey})
	})
	z := &zoneBack{cave: c}
	z.begin(t, shaman)
	z.castBeam(t, z.master, shamanLabel, 18, 7)
	c.execSQL(t, `UPDATE combatants SET hp_current = 1 WHERE id = $1`, c.id(t, shamanLabel))
	return z, c.get(t, c.master)
}

func TestUndoOfAWalkThatDefeatedAConcentratingCreature(t *testing.T) {
	t.Parallel()
	z, e := wallAndShaman(t)
	z.e = z.passTo(t, e, "Toren")
	z.mustCastArea(t, z.caio, "Toren", moonbeamKey, slotOfLevel(2), at(15, 8), nil)
	z.passTo(t, z.get(t, z.master), shamanLabel)
	z.wantCaughtBack(t, "a walk that defeats the Xamã", func() {
		z.h.roller.queue(1, 5, 5)
		z.mustMove(t, z.master, shamanLabel, 15, 8)
	})
}

func TestUndoOfACastThatDefeatedAConcentratingCreature(t *testing.T) {
	t.Parallel()
	z, e := wallAndShaman(t)
	z.passTo(t, e, "Pensantus")
	z.wantCaughtBack(t, "a Wall of Fire over the Xamã", func() {
		z.h.roller.queue(1, 8, 8, 8, 8, 8)
		z.mustCastArea(t, z.ana, "Pensantus", wallOfFireKey, slotOfLevel(4), at(9, 8), nil, northWall(playv1.WallSide_WALL_SIDE_LEFT))
	})
}

func TestAPlayerReadsNothingOfAHiddenCreaturesCatchAndItsUndo(t *testing.T) {
	t.Parallel()
	c := ogreWalksIntoTheBeam(t)
	c.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, c.id(t, "Ogro"))
	read := func() (out []proto.Message) {
		for _, u := range []*user{c.ana, c.bia} {
			enc := c.get(t, u)
			log := c.log(t, u, enc)
			enc.Revision = 0 // every change of a combat moves it
			out = append(out, enc, log)
			for _, w := range c.windows(t, u) {
				out = append(out, w)
			}
		}
		return out
	}
	want := read()
	c.h.roller.queue(1, 5, 5)
	c.mustMove(t, c.master, "Ogro", 10, 7)
	if got := read(); !slices.EqualFunc(got, want, proto.Equal) {
		t.Errorf("the players read %v of the catch, want %v", got, want)
	}
	c.undoLast(t)
	if got := read(); !slices.EqualFunc(got, want, proto.Equal) {
		t.Errorf("the players read %v after the undo, want %v", got, want)
	}
}
