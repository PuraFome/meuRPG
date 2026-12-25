package play

import (
	"testing"

	campaignsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaigns/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The undo of what showed or moved a copy (RN-20). A label once read stays, and no two combatants share one.

// Two casts, the older one's save answered last: undoing the younger cast keeps what the answer showed, and undoing the
// older one after it leaves the hidden copies with a number each.
func TestCopiesUndoUnderALaterAnswerKeepsEveryLabelDistinct(t *testing.T) {
	t.Parallel()
	c := greaseCave(t)
	c.hideVampire(t)
	for _, set := range []struct{ was, now string }{{"Ogro", "Copia 1"}, {"Goblin", "Copia 2"}, {"Vampiro", "Copia 3"}} {
		c.execSQL(t, `UPDATE combatants SET label = $2, unread_name = 'Copia', hidden = true WHERE id = $1`, c.id(t, set.was), set.now)
	}
	c.execSQL(t, `UPDATE combatants SET grid_col = 13, grid_row = 7 WHERE label = 'Copia 2'`)
	c.setRules(t, func(r *campaignsv1.TableRules) {
		r.HiddenAreaHits = campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_REVEAL
	})
	c.mustCastArea(t, c.ana, "Pensantus", greaseKey, slotOfLevel(1), at(8, 7), nil)
	w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil {
		t.Fatal("the master is not asked the save of the first cast")
	}
	c.execSQL(t, `UPDATE combatants SET action_used = false, spell_cast = false WHERE label = 'Pensantus'`)
	c.h.roller.queue(10, 10)
	c.mustCastArea(t, c.ana, "Pensantus", thunderwave, slotOfLevel(1), nil, toward(1, 0))
	c.wantCopies(t, c.ana, "the second cast", "Copia", "Copia")
	if _, err := c.answerBoss(t, w, 1, false); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	c.wantCopies(t, c.ana, "the answer to the first cast", "Copia", "Copia", "Copia 2")

	c.undoLast(t)
	c.wantCopies(t, c.ana, "the second cast undone", "Copia", "Copia 2")
	c.wantCopies(t, c.master, "the second cast undone", "Copia", "Copia 1", "Copia 2", "Copia 3")

	c.undoLast(t)
	c.wantCopies(t, c.ana, "both casts undone", "Copia")
	c.wantCopies(t, c.master, "both casts undone", "Copia", "Copia 1", "Copia 2", "Copia 3")
	if n := c.unreadRows(t, "Copia"); n != 3 {
		t.Errorf("unread copies after both undos = %d, want 3", n)
	}
}

func TestCopiesUndoOfTheAnswerToAKeptSaveGivesTheLabelBack(t *testing.T) {
	t.Parallel()
	a, _ := quietFight(t, []string{"Draco"}, "Draco")
	a.setRules(t, func(r *campaignsv1.TableRules) {
		r.HiddenAreaHits = campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_REVEAL
	})
	w := quietWindow(t, a, 1)
	a.execSQL(t, `UPDATE combatants SET label = 'Draco 2', unread_name = 'Draco' WHERE id = $1`, a.id(t, "Draco"))
	a.mustResist(t, w)
	a.wantCopies(t, a.ana, "after the answer", "Draco", "Draco")
	a.undoLast(t, a.get(t, a.master))
	a.wantCopies(t, a.ana, "after the undo", "Draco")
	a.wantCopies(t, a.master, "after the undo", "Draco", "Draco 2")
	if n := a.unreadRows(t, "Draco"); n != 1 {
		t.Errorf("unread copies after the undo = %d, want 1", n)
	}
}

// A summoned creature takes the name of a hidden copy, which moves on; the undo of the summon gives the label back.
func TestCopiesUndoOfASummonGivesTheHiddenCopyItsLabelBack(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	e := a.summonersFight(t)
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) { r.Count, r.Name, r.Hidden = 1, "Fera", new(true) })
	e = a.toSalvia(t, e)
	if _, err := a.cast(t, a.bia, e, "Sálvia", conjureAnimals, slotOfLevel(3), nil, func(r *playv1.CastSpellRequest) {
		r.Roll = &playv1.CastSpellRequest_D20Face{D20Face: 11}
		r.Summon = &playv1.SummonChoice{Option: 1, CreatureKeys: []string{direWolf, direWolf}, Names: []string{"Fera", "Lobo"}}
	}); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	a.wantCopies(t, a.master, "with the creatures", "Fera", "Fera", "Fera 2")
	a.wantCopies(t, a.caio, "with the creatures", "Fera", "Fera")
	a.undoLast(t, e)
	a.wantCopies(t, a.master, "after the undo", "Fera", "Fera")
	a.wantCopies(t, a.caio, "after the undo", "Fera")
	if n := a.unreadRows(t, "Fera"); n != 1 {
		t.Errorf("unread copies after the undo = %d, want 1", n)
	}
}
