package play

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dbtest"
)

// The master's undo of a consumable used in a running combat: the unit goes back to its place on the sheet it came
// from, with what the use spent and did. These tests need the database.

// magicItems is the character's sheet entries in order: id, key and whether the character is attuned.
func (s *stocked) magicItems(t *testing.T, c *charactersv1.Character) []string {
	t.Helper()
	cur, err := s.master.characters.GetCharacter(t.Context(), connect.NewRequest(&charactersv1.GetCharacterRequest{CampaignId: s.campaignID, CharacterId: c.GetId()}))
	if err != nil {
		t.Fatalf("GetCharacter() error = %v", err)
	}
	var out []string
	for _, it := range cur.Msg.GetCharacter().GetSheet().GetFull().GetMagicItems() {
		out = append(out, fmt.Sprintf("%s %s %v", it.GetId(), it.GetKey(), it.GetAttuned()))
	}
	return out
}

func TestUndoingAUsedConsumablePutsEverythingBack(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		key   string
		setup func(t *testing.T, f *potionFight)
		use   func(t *testing.T, f *potionFight)
	}{
		"a healing potion drunk": {potionCommon, func(t *testing.T, f *potionFight) {
			t.Helper()
			f.hurt(t, f.toren, 1)
		}, drinkAs(potionCommon)},
		"a potion given to somebody at 0 with death saves": {potionCommon, func(t *testing.T, f *potionFight) {
			t.Helper()
			f.hurt(t, f.pens, 0)
			for _, face := range []int32{5, 14} { // a failure and a success, each on its own turn
				f.e = f.passTo(t, f.e, "Pensantus")
				if _, err := f.deathSave(t, f.master, f.e, "Pensantus", deathFace(face)); err != nil {
					t.Fatalf("RollDeathSave(%d) error = %v", face, err)
				}
				f.e = f.passTo(t, f.e, "Toren")
			}
		}, func(t *testing.T, f *potionFight) {
			t.Helper()
			f.mustUse(t, f.caio, f.toren, potionCommon, giveTo(f.pens))
		}},
		"a resistance potion": {potionFire, nil, func(t *testing.T, f *potionFight) {
			t.Helper()
			f.mustUse(t, f.caio, f.toren, potionFire, giveTo(f.pens))
		}},
		"a second resistance potion that replaced the first": {potionFire, func(t *testing.T, f *potionFight) {
			t.Helper()
			f.mustUse(t, f.caio, f.toren, potionFire, giveTo(f.pens))
			f.e = f.passTo(t, f.e, "Pensantus")
		}, func(t *testing.T, f *potionFight) {
			t.Helper()
			f.mustUse(t, f.ana, f.pens, potionFire)
		}},
		"a scroll":            {scrollFirst, nil, drinkAs(scrollFirst)},
		"an oil":              {oilSharpness, nil, drinkAs(oilSharpness)},
		"a text only potion":  {potionClimb, nil, drinkAs(potionClimb)},
		"a potion at maximum": {potionCommon, nil, drinkAs(potionCommon)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newPotionFight(t, tc.key)
			w := newUndoWatch(t, f.armed)
			if tc.setup != nil { // after the watch, whose own correction would reset the death saves
				tc.setup(t, f)
			}
			w.run(t, name, nil, func() { tc.use(t, f) })
		})
	}
}

// drinkAs is Toren's player using the item on Toren.
func drinkAs(key string) func(t *testing.T, f *potionFight) {
	return func(t *testing.T, f *potionFight) { t.Helper(); f.mustUse(t, f.caio, f.toren, key) }
}

func TestUndoingAUsePutsTheUnitBackAtItsPlaceOnTheSheet(t *testing.T) {
	t.Parallel()
	f := newPotionFight(t, potionCommon, potionGreater, potionSuperior)
	before := f.magicItems(t, f.toren)
	for _, key := range []string{potionCommon, potionGreater, potionSuperior} { // the first, the middle and the last
		f.mustUse(t, f.caio, f.toren, key)
		f.undoNewest(t)
		if got := f.magicItems(t, f.toren); !slices.Equal(got, before) {
			t.Errorf("after the undo of %s the sheet holds %v, want %v", key, got, before)
		}
	}
}

func TestUndoingAUseOfAnAttunedItemPutsItBackAttuned(t *testing.T) {
	t.Parallel()
	const candle = "item:candle-of-invocation"
	f := newPotionFight(t, candle)
	f.master.attuneTo(t, f.campaignID, f.toren.GetId(), f.entryOf(t, f.toren, candle))
	before := f.magicItems(t, f.toren)
	f.mustUse(t, f.caio, f.toren, candle)
	f.undoNewest(t)
	if got := f.magicItems(t, f.toren); !slices.Equal(got, before) {
		t.Errorf("after the undo the sheet holds %v, want %v", got, before)
	}
}

func TestUndoingAUseOfAnAttunedItemAfterTheSheetChanged(t *testing.T) {
	t.Parallel()
	const candle = "item:candle-of-invocation"
	for name, tc := range map[string]struct {
		added   []string
		attune  bool
		attuned bool
	}{
		"under a new id it comes back attuned":  {[]string{scrollFirst}, false, true},
		"with three others attuned it does not": {[]string{"item:cloak-of-protection", "item:ring-of-protection", "item:amulet-of-health"}, true, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newPotionFight(t, candle)
			f.master.attuneTo(t, f.campaignID, f.toren.GetId(), f.entryOf(t, f.toren, candle))
			f.mustUse(t, f.caio, f.toren, candle)
			f.toren = f.withItems(t, f.toren, tc.added...) // the first takes the id the candle left
			if tc.attune {
				for _, key := range tc.added {
					f.master.attuneTo(t, f.campaignID, f.toren.GetId(), f.entryOf(t, f.toren, key))
				}
			}
			f.undoNewest(t)
			got := f.magicItems(t, f.toren)
			if want := fmt.Sprintf(" %s %v", candle, tc.attuned); len(got) != len(tc.added)+1 || !strings.HasSuffix(got[0], want) {
				t.Errorf("after the undo the sheet holds %v, want the candle first, attuned %v", got, tc.attuned)
			}
		})
	}
}

func TestUndoingAUseAfterTheSheetChanged(t *testing.T) {
	t.Parallel()
	t.Run("the unit put back by hand is not added twice", func(t *testing.T) {
		t.Parallel()
		f := newPotionFight(t, potionCommon)
		before := f.magicItems(t, f.toren)
		f.mustUse(t, f.caio, f.toren, potionCommon)
		f.toren = f.withItems(t, f.toren, potionCommon) // takes the id the unit left
		f.undoNewest(t)
		if got := f.magicItems(t, f.toren); !slices.Equal(got, before) {
			t.Errorf("after the undo the sheet holds %v, want %v", got, before)
		}
	})
	t.Run("a unit put back by hand under a new id does not stop the used one", func(t *testing.T) {
		t.Parallel()
		f := newPotionFight(t, potionCommon, scrollFirst)
		before := f.magicItems(t, f.toren)
		f.mustUse(t, f.caio, f.toren, potionCommon)
		f.toren = f.withItems(t, f.toren, potionCommon) // the scroll holds a higher id, so the copy gets a new one
		f.undoNewest(t)
		if got, want := f.magicItems(t, f.toren), slices.Concat(before, []string{"m3 " + potionCommon + " false"}); !slices.Equal(got, want) {
			t.Errorf("after the undo the sheet holds %v, want %v", got, want)
		}
	})
	t.Run("the user's character was deleted", func(t *testing.T) {
		t.Parallel()
		f := newPotionFight(t, potionCommon)
		f.hurt(t, f.pens, 1)
		f.mustUse(t, f.caio, f.toren, potionCommon, giveTo(f.pens))
		id := f.lastEventID(t, f.e)
		f.execSQL(t, `UPDATE characters SET reserved = true, player_user_id = NULL WHERE id = $1`, f.toren.GetId())
		if _, err := f.master.characters.DeleteReservedCharacter(t.Context(), connect.NewRequest(&charactersv1.DeleteReservedCharacterRequest{CampaignId: f.campaignID, CharacterId: f.toren.GetId()})); err != nil {
			t.Fatalf("DeleteReservedCharacter() error = %v", err)
		}
		if err := f.undo(t, f.master, f.e, id); err != nil {
			t.Fatalf("UndoLastAction() error = %v", err)
		}
		if hp := f.vitals(t, f.pens).GetHitPointsCurrent(); hp != 1 {
			t.Errorf("after the undo Pensantus has %d hit points, want 1", hp)
		}
	})
	t.Run("another item under the freed id keeps it, and the unit comes back too", func(t *testing.T) {
		t.Parallel()
		f := newPotionFight(t, potionCommon)
		f.mustUse(t, f.caio, f.toren, potionCommon)
		f.toren = f.withItems(t, f.toren, scrollFirst)
		f.undoNewest(t)
		if got := f.magicItems(t, f.toren); len(got) != 2 || !f.holds(t, f.toren, potionCommon) || !f.holds(t, f.toren, scrollFirst) {
			t.Errorf("after the undo the sheet holds %v, want the potion and the scroll", got)
		}
	})
}

func TestUndoingAUseIsRefusedWhenACharacterChanged(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(t *testing.T, f *potionFight){
		"the receiver's hit points": func(t *testing.T, f *potionFight) {
			t.Helper()
			f.correct(t, f.pens, hpIs(2))
		},
		"the user was corrected": func(t *testing.T, f *potionFight) {
			t.Helper()
			f.correct(t, f.toren, hpIs(2))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newPotionFight(t, potionCommon)
			f.hurt(t, f.pens, 1)
			f.mustUse(t, f.caio, f.toren, potionCommon, giveTo(f.pens))
			id := f.lastEventID(t, f.e)
			change(t, f)
			wantBlockedBy(t, "the undo", f.undo(t, f.master, f.e, id), blockedUndoTargetChanged)
			if f.holds(t, f.toren, potionCommon) {
				t.Error("the refused undo put the unit back")
			}
		})
	}
}

func TestAUseThatTheFightHasNoUndoForClosesTheChain(t *testing.T) {
	t.Parallel()
	wantNone := func(t *testing.T, f *potionFight) {
		t.Helper()
		if got := f.log(t, f.master, f.e).GetUndoableEventId(); got != "" {
			t.Errorf("the undoable event = %q, want none", got)
		}
	}
	t.Run("a use of a character outside the combat", func(t *testing.T) {
		t.Parallel()
		f := fightWithout(t, []string{scrollFirst}, "Brisa")
		if _, err := f.adjustHP(t, f.e, "Goblin", healHP(1)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
		}
		f.lastEventID(t, f.e) // the heal of the goblin is undoable until the use
		f.mustUse(t, f.bia, f.bri, scrollFirst)
		wantNone(t, f)
	})
	t.Run("a use in a combat in setup", func(t *testing.T) {
		t.Parallel()
		s := newStocked(t, scrollFirst)
		f := &potionFight{stocked: s, e: s.start(t, plan{
			npcs:     []*playv1.Participant{{CharacterId: s.goblin.GetId()}},
			npcRolls: []int{3},
			players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
			setup:    true,
		})}
		f.mustUse(t, f.caio, f.toren, scrollFirst)
		wantNone(t, f)
	})
}

// Two presses of the master's undo on the same use: one waits for the other on the session's row, and the second names an
// event that is no longer the last. Nothing reads a PostgreSQL view, so it runs on CockroachDB too.
func TestTwoUndosOfTheSameUseTakeTurns(t *testing.T) {
	t.Parallel()
	dbtest.PoolSize(t, 2)
	f := newPotionFight(t, potionCommon)
	f.hurt(t, f.toren, 1)
	if _, err := f.adjustHP(t, f.e, "Goblin", healHP(1)); err != nil { // the action before, which a second undo would reach
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	for round := range 10 {
		f.mustUse(t, f.caio, f.toren, potionCommon)
		id := f.lastEventID(t, f.e)
		start := dbtest.NewBarrier(2)
		errs := make(chan error, 2)
		for range 2 {
			go func() { start.Wait(); errs <- f.undo(t, f.master, f.e, id) }()
		}
		first, second := <-errs, <-errs
		if first != nil {
			first, second = second, first
		}
		if first != nil || connect.CodeOf(second) != connect.CodeAborted {
			t.Fatalf("round %d: the undos = %v and %v, want one applied and one aborted", round, first, second)
		}
		if hp := f.vitals(t, f.toren).GetHitPointsCurrent(); hp != 1 || len(f.magicItems(t, f.toren)) != 1 {
			t.Fatalf("round %d: %d hit points and the sheet %v, want 1 and the potion once", round, hp, f.magicItems(t, f.toren))
		}
	}
}

// The undo beside another use (a scroll, which costs no action): one waits for the other. Either the undo ran first and
// the scroll after it, or the scroll is the last event and the undo is aborted.
func TestAnUndoCrossingASecondUseTakesTurns(t *testing.T) {
	t.Parallel()
	dbtest.PoolSize(t, 2)
	f := newPotionFight(t, potionCommon, scrollFirst)
	scroll := f.entryOf(t, f.toren, scrollFirst)
	for round := range 10 {
		f.mustUse(t, f.caio, f.toren, potionCommon)
		id := f.lastEventID(t, f.e)
		start := dbtest.NewBarrier(2)
		undoErr, useErr := make(chan error, 1), make(chan error, 1)
		go func() { start.Wait(); undoErr <- f.undo(t, f.master, f.e, id) }()
		go func() {
			start.Wait()
			_, err := f.use(t, f.caio, f.toren, scrollFirst, func(r *playv1.UseConsumableRequest) { r.EntryId = scroll })
			useErr <- err
		}()
		uerr, serr := <-undoErr, <-useErr
		if serr != nil || uerr != nil && connect.CodeOf(uerr) != connect.CodeAborted {
			t.Fatalf("round %d: undo = %v and scroll = %v, want the scroll used and the undo applied or aborted", round, uerr, serr)
		}
		if f.holds(t, f.toren, scrollFirst) || f.holds(t, f.toren, potionCommon) != (uerr == nil) {
			t.Fatalf("round %d: the sheet holds %v after undo = %v", round, f.magicItems(t, f.toren), uerr)
		}
		f.undoNewest(t) // the scroll
		if uerr != nil {
			f.undoNewest(t) // the potion
		}
	}
}
