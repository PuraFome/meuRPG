package play

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	campaignsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaigns/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/undotest"
)

// A concentration on a spell that holds nobody ends (SRD 5.1: Hold Person and Ray of Enfeeblement end for a target that
// saves). These tests need the database.

const suggestionSpell = "spell:suggestion"

func (a *armed) wantOn(t *testing.T, when, label, spell string) {
	t.Helper()
	if got := a.concentratingOn(t, label); got != spell {
		t.Errorf("%s: %s concentrates on %q, want %q", when, label, got, spell)
	}
}

func TestConcentrationOnACastThatHoldsNobodyEnds(t *testing.T) {
	t.Parallel()
	t.Run("every target saves", func(t *testing.T) {
		t.Parallel()
		a, e := holdTable(t)
		a.h.roller.queue(20)
		a.mustCast(t, a.ana, e, "Pensantus", holdPerson, slotOfLevel(2), a.at(t, "Goblin"), noCastRoll)
		a.wantOn(t, "after the save", "Pensantus", "")
		if got := usedSlots(a.vitals(t, a.pens), 2); got != 1 {
			t.Errorf("slots spent = %d, want 1", got)
		}
		a.correct(t, a.pens, hpIs(a.vitals(t, a.pens).GetHitPointsCurrent()-3))
		if w := a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE); w != nil {
			t.Errorf("damage asks %v, want no concentration save", w)
		}
	})
	t.Run("the undo of that cast", func(t *testing.T) {
		t.Parallel()
		a, e := holdTable(t)
		a.h.roller.queue(20)
		a.mustCast(t, a.ana, e, "Pensantus", holdPerson, slotOfLevel(2), a.at(t, "Goblin"), noCastRoll)
		a.undoLast(t, e)
		a.wantOn(t, "after the undo", "Pensantus", "")
		if got := usedSlots(a.vitals(t, a.pens), 2); got != 0 {
			t.Errorf("slots spent after the undo = %d, want 0", got)
		}
	})
	t.Run("an attack that misses", func(t *testing.T) {
		t.Parallel()
		a, e := holdTable(t)
		a.h.roller.queue(1)
		a.mustCast(t, a.ana, e, "Pensantus", enfeebleSpell, slotOfLevel(2), a.at(t, "Goblin"), poolInApp)
		a.wantOn(t, "after the miss", "Pensantus", "")
	})
	t.Run("a spell the app narrates keeps it", func(t *testing.T) {
		t.Parallel()
		a, e := holdTable(t)
		a.h.roller.queue(20)
		a.mustCast(t, a.ana, e, "Pensantus", suggestionSpell, slotOfLevel(2), a.at(t, "Goblin"), noCastRoll)
		a.wantOn(t, "after the cast", "Pensantus", suggestionSpell)
	})
}

func TestConcentrationEndsWithTheLastSave(t *testing.T) {
	t.Parallel()
	t.Run("the only target saves at the end of its turn", func(t *testing.T) {
		t.Parallel()
		a, e := holdTable(t)
		a.h.roller.queue(1)
		a.mustCast(t, a.ana, e, "Pensantus", holdPerson, slotOfLevel(2), a.at(t, "Goblin"), noCastRoll)
		a.wantOn(t, "held", "Pensantus", holdPerson)
		a.endOfTurnSave(t, e, "Goblin", 20)
		a.wantOn(t, "after the save", "Pensantus", "")
		if got := a.concentrationLines(t, a.master, e); got != 1 {
			t.Errorf("the master reads %d lines of the concentration that ended, want 1", got)
		}
	})
	t.Run("one of two targets is still held", func(t *testing.T) {
		t.Parallel()
		a, e := holdTable(t)
		a.h.roller.queue(1, 1)
		a.mustCast(t, a.ana, e, "Pensantus", holdPerson, slotOfLevel(3), a.at(t, "Goblin", "Capitão Goblin"), noCastRoll)
		a.endOfTurnSave(t, e, "Goblin", 20)
		a.wantOn(t, "after one save", "Pensantus", holdPerson)
	})
	t.Run("an effect of its own for each target", func(t *testing.T) {
		t.Parallel()
		a, e := holdTable(t, banditA, banditB)
		a.h.roller.queue(1, 1)
		a.mustCast(t, a.ana, e, "Pensantus", slowSpell, slotOfLevel(3), a.at(t, "Bandido", "Bandida"), noCastRoll)
		a.endOfTurnSave(t, e, "Bandido", 20)
		a.wantOn(t, "after one save", "Pensantus", slowSpell)
	})
}

// The quiet save of a hidden creature holds the concentration until the master answers it, and the line that says it ended
// is read by who reads the line of the cast (RN-10).
func TestConcentrationWaitsForTheQuietSaveOfAHiddenCreature(t *testing.T) {
	t.Parallel()
	a, e := quietFight(t, []string{"Draco"}, "Draco")
	w := cloudAt(t, a, 10, 5, 1)
	a.wantOn(t, "with the save waiting", "Pensantus", charmCloud)
	streams := a.listen(t)
	a.mustResist(t, w, "Draco")
	heard := a.heard(t, streams)
	_, after, _ := strings.Cut(heard, "ana[")
	if got, _, _ := strings.Cut(after, "]"); !strings.Contains(got, "CombatLogChanged") {
		t.Errorf("the hints = %s, want the caster's player told that the log changed", heard)
	}
	a.wantOn(t, "after the creature resisted", "Pensantus", "")
	if got := a.concentrationLines(t, a.ana, e); got != 1 {
		t.Errorf("the player reads %d lines of a concentration that ended, want 1", got)
	}
	a.undoLast(t, e)
	a.wantOn(t, "after the undo", "Pensantus", charmCloud)
}

// A creature that falls while its kept save waits takes nothing from the cast, and nobody is left to hold.
func TestConcentrationEndsWhenTheOnlyQuietTargetFallsBeforeTheAnswer(t *testing.T) {
	t.Parallel()
	a, e := quietFight(t, []string{"Draco"}, "Draco")
	w := cloudAt(t, a, 10, 5, 1)
	if _, err := a.adjustHP(t, e, "Draco", damageHP(1000)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	a.mustResist(t, w) // the master passes
	a.wantOn(t, "after the answer", "Pensantus", "")
	if got := a.concentrationLines(t, a.ana, e); got != 1 {
		t.Errorf("the player reads %d lines of a concentration that ended, want 1", got)
	}
}

// The line of a hidden caster's concentration ending is the master's.
func TestTheEndOfAHiddenCastersConcentrationIsTheMasters(t *testing.T) {
	t.Parallel()
	a, e := holdTable(t)
	a.setHidden(t, e, "Goblin")
	a.catalogEffect(t, e, holdPerson, "Toren", "Goblin")
	a.endOfTurnSave(t, e, "Toren", 20)
	a.wantOn(t, "after the save", "Goblin", "")
	a.wantEndedForTheMasterAlone(t, e)
}

// The end of a visible caster's concentration is read with the cast, whoever it held.
func TestTheEndOfAConcentrationOnAHiddenTargetIsReadWithTheCast(t *testing.T) {
	t.Parallel()
	a, e := holdTable(t)
	a.setHidden(t, e, "Goblin")
	a.catalogEffect(t, e, holdPerson, "Goblin", "Pensantus")
	a.endOfTurnSave(t, e, "Goblin", 20)
	if got := byLabel(t, a.get(t, a.ana), "Pensantus").GetConcentrationSpell(); got != "" {
		t.Errorf("Pensantus's player reads the concentration %q, want none", got)
	}
	if got := a.concentrationLines(t, a.ana, e); got != 1 {
		t.Errorf("the caster's player reads %d lines of the concentration that ended, want 1", got)
	}
}

// stamp is a time as protojson writes it.
var stamp = regexp.MustCompile(`\d{4}-\d\d-\d\dT[0-9:.]+Z`)

// readOfCloud is what the players read of a cast of the cloud at 10,5, with the hidden Draco on the square told.
func readOfCloud(t *testing.T, rule campaignsv1.HiddenAreaHitRule, col, row int32) []string {
	t.Helper()
	a, e := quietFight(t, []string{"Draco"}, "Draco")
	a.setRules(t, func(r *campaignsv1.TableRules) { r.HiddenAreaHits = rule })
	a.put(t, "Draco", col, row)
	a.h.roller.queue(20)
	res, err := a.cast(t, a.ana, a.get(t, a.master), "Pensantus", charmCloud, slotOfLevel(3), nil, func(r *playv1.CastSpellRequest) {
		r.Area = &playv1.CastSpellRequest_Origin{Origin: at(10, 5)}
	})
	if err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	w := &undoWatch{a: a, names: undotest.NewNames()}
	out := w.protoLines(t, "ana/answer", res)
	out = append(out, w.protoLines(t, "ana/log", a.log(t, a.ana, e))...)
	out = append(out, w.protoLines(t, "bia/log", a.log(t, a.bia, e))...)
	for i := range out {
		out[i] = stamp.ReplaceAllString(out[i], "time")
	}
	return out
}

// An area that holds nobody reads the same to the players, empty or with a hidden creature that passes at once (RN-10).
func TestAnAreaThatHoldsNobodyReadsTheSameWithAHiddenCreatureInIt(t *testing.T) {
	t.Parallel()
	for _, rule := range []campaignsv1.HiddenAreaHitRule{campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_KEEP_HIDDEN, campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_ASK} {
		empty, held := readOfCloud(t, rule, 17, 1), readOfCloud(t, rule, 10, 6)
		if !slices.Equal(empty, held) {
			t.Errorf("%v: the players read, apart:\n%s", rule, strings.Join(undotest.Difference(empty, held), "\n"))
		}
	}
}

func (a *armed) concentrationLines(t *testing.T, u *user, e *playv1.Encounter) (n int) {
	t.Helper()
	for _, en := range a.logEntries(t, u, e) {
		if en.GetConcentrationEnded() {
			n++
		}
	}
	return n
}

func (a *armed) wantEndedForTheMasterAlone(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	if got := a.concentrationLines(t, a.master, e); got != 1 {
		t.Errorf("the master reads %d lines of the concentration that ended, want 1", got)
	}
	if got := a.concentrationLines(t, a.ana, e); got != 0 {
		t.Errorf("a player reads %d lines of the concentration that ended, want none", got)
	}
}

// A spell attack whose hit is stopped by Shield holds nobody: the concentration ends once, and its undo gives it back.
func TestAHitThatShieldStopsEndsTheConcentration(t *testing.T) {
	t.Parallel()
	a := newDuel(t, tempMod())
	e := a.hitFight(t)
	a.mustCast(t, a.ana, e, "Pensantus", tableMark, slotOfLevel(1), a.at(t, "Brisa"), d20Face(7))
	a.wantOn(t, "with the hit waiting", "Pensantus", tableMark)
	w := a.windowOf(t, a.bia, playv1.ReactionKind_REACTION_KIND_SHIELD)
	if w == nil {
		t.Fatal("Brisa has no Shield window")
	}
	a.mustAnswer(t, a.bia, e, w.GetId(), useAnswer(1))
	a.wantOn(t, "after Shield", "Pensantus", "")
	if got := a.concentrationLines(t, a.master, e); got != 1 {
		t.Errorf("the master reads %d lines of the concentration that ended, want 1", got)
	}
	a.undoLast(t, e)
	a.wantOn(t, "after the undo", "Pensantus", tableMark)
}

// Web holds its area with nobody caught: a save against it ends nothing.
func TestAWebKeepsItsConcentrationAfterTheSave(t *testing.T) {
	t.Parallel()
	c := goblinStart(t)
	c.h.roller.queue(20)
	c.answerStart(t, c.master, effectSaveInApp)
	c.wantOn(t, "after the save", "Pensantus", webKey)
	if got := len(zonesOf(c.get(t, c.master), webKey)); got != 1 {
		t.Errorf("webs on the map = %d, want 1", got)
	}
}

// Hunter's Mark may move to another creature when its target drops, so the concentration stays.
func TestHuntersMarkKeepsItsConcentrationWhenTheTargetDrops(t *testing.T) {
	t.Parallel()
	a := newRangers(t)
	e := a.castersFight(t, 1)
	a.passTo(t, e, "Brisa")
	a.mustCast(t, a.bia, e, "Brisa", huntersMark, slotOfLevel(1), a.at(t, "Goblin"), noCastRoll)
	if _, err := a.adjustHP(t, e, "Goblin", damageHP(500)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	a.wantOn(t, "after the target drops", "Brisa", huntersMark)
}

// Who falls in one change stops concentrating, and what the concentration held leaves a target that comes later in the
// same change.
func TestAConcentrationLostInAChangeLeavesTheLaterTargets(t *testing.T) {
	t.Parallel()
	incapacitate := func(t *testing.T, a *armed, e *playv1.Encounter) *playv1.Encounter {
		t.Helper()
		return a.mustAddEffect(t, e, hypnoticSpell, []string{"Brisa", "Toren"}, nil).GetEncounter()
	}
	t.Run("Shield of Faith", func(t *testing.T) {
		t.Parallel()
		a := newCastersWithShieldOfFaith(t)
		a.castersFight(t, 1)
		e := a.turnOf(t, "Brisa")
		before := byLabel(t, e, "Toren").GetArmorClassBonus()
		a.mustCast(t, a.bia, e, "Brisa", shieldOfFaithKey, slotOfLevel(1), a.at(t, "Toren"), noCastRoll)
		toren := byLabel(t, incapacitate(t, a, e), "Toren")
		if got := toren.GetArmorClassBonus(); got != before {
			t.Errorf("Toren's armor class bonus = %d, want %d", got, before)
		}
		if f := cardOf(t, toren, shieldOfFaithKey); f != nil {
			t.Errorf("the Shield of Faith card is still on Toren: %v", f)
		}
	})
	t.Run("Hold Person", func(t *testing.T) {
		t.Parallel()
		a := newCastersWithShieldOfFaith(t)
		a.castersFight(t, 1)
		e := a.turnOf(t, "Brisa")
		a.catalogEffect(t, e, holdPerson, "Toren", "Brisa")
		if !hasCondition(a.get(t, a.master), t, "Toren", paralyzedC) {
			t.Fatal("Toren is not paralyzed: the test proves nothing")
		}
		if got := byLabel(t, incapacitate(t, a, e), "Toren"); cardOf(t, got, holdPerson) != nil || hasCondition(a.get(t, a.master), t, "Toren", paralyzedC) {
			t.Errorf("Toren is still held: conditions %v", got.GetConditions())
		}
	})
}
