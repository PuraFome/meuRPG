package play

import (
	"regexp"
	"slices"
	"testing"
	"time"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// "Deixar passar" on a question that lets no held action go on is a step of its own: the master's first "Desfazer" opens
// the question again, the second takes back what came before it. These tests need the database.

// passCase is a question ready to be passed. strike does what opens it, calling mark right before the action the
// second undo takes back, and says who passes and which window.
type passCase struct {
	name   string
	fight  func(t *testing.T) (*armed, *playv1.Encounter)
	strike func(t *testing.T, a *armed, e *playv1.Encounter, mark func()) (*user, string)
}

func casterFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newCasters(t)
	e := a.castersFightNPCFirst(t)
	return a, e
}

// shieldStrike is the Capitão's hit on Pensantus, whose Shield the passer answers.
func shieldStrike(byMaster bool) func(*testing.T, *armed, *playv1.Encounter, func()) (*user, string) {
	return func(t *testing.T, a *armed, e *playv1.Encounter, mark func()) (*user, string) {
		t.Helper()
		mark()
		a.mustAttack(t, a.master, e, "Capitão Goblin", sword, "Pensantus", d20(9))
		passer := a.ana
		if byMaster {
			passer = a.master
		}
		return passer, a.windowOf(t, passer, shieldKind).GetId()
	}
}

var undonePasses = []passCase{
	{"Shield passed by the player", casterFight, shieldStrike(false)},
	{"Shield passed by the master for the player", casterFight, shieldStrike(true)},
	{
		"Parry",
		func(t *testing.T) (*armed, *playv1.Encounter) {
			t.Helper()
			return parryFight(t, knightKey, knight)
		},
		func(t *testing.T, a *armed, e *playv1.Encounter, mark func()) (*user, string) {
			t.Helper()
			mark()
			a.mustAttack(t, a.caio, e, "Toren", battleaxe, knight, d20(knightHit))
			return a.master, a.windowOf(t, a.master, parryKind).GetId()
		},
	},
	{
		"Hellish Rebuke",
		func(t *testing.T) (*armed, *playv1.Encounter) {
			t.Helper()
			return reactorFight(t, pactWarlock)
		},
		rebukeStrike,
	},
	{"Shield inside an attack held for Protection", bearerFight, protectedShieldStrike},
}

// rebukeStrike is the Goblin's damage on Reator, whose Hellish Rebuke Ana answers.
func rebukeStrike(t *testing.T, a *armed, e *playv1.Encounter, mark func()) (*user, string) {
	t.Helper()
	return rebukeStrikeWith(d20(15))(t, a, e, mark)
}

// rebukeStrikeWith is rebukeStrike with the Goblin's attack rolled as roll says.
func rebukeStrikeWith(roll func(*playv1.RollAttackRequest)) func(*testing.T, *armed, *playv1.Encounter, func()) (*user, string) {
	return func(t *testing.T, a *armed, e *playv1.Encounter, mark func()) (*user, string) {
		t.Helper()
		hit := a.mustAttack(t, a.master, e, "Goblin", sword, "Reator", roll).GetPendingDamage()
		a.mustDamage(t, a.master, e, hit.GetId(), typedDamage(3))
		mark()
		if _, err := a.settle(t, a.master, e, hit.GetId(), true); err != nil {
			t.Fatalf("ApplyPendingDamage() error = %v", err)
		}
		return a.ana, a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_HELLISH_REBUKE).GetId()
	}
}

// bearerFight is the casters' fight with Toren, next to Pensantus, holding a shield and the Protection style.
func bearerFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		a.toren = newShieldBearer(t, a, a.caio, "Toren")
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 3, abilities(10, 14, 12, 16, 10),
			nil, []string{fireBolt}, []string{shieldSpell}, []string{shieldSpell})
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3, abilities(10, 16, 14, 16, 8),
			[]string{maceKey}, []string{sacredFlame}, nil, []string{cureWounds})
	})
	e := a.castersFightNPCFirst(t)
	return a, e
}

// protectedShieldStrike is the Capitão's attack on Pensantus, held for Toren's Protection; used, it goes on to
// Pensantus's Shield.
func protectedShieldStrike(t *testing.T, a *armed, e *playv1.Encounter, mark func()) (*user, string) {
	t.Helper()
	mark()
	a.mustAttack(t, a.master, e, "Capitão Goblin", sword, "Pensantus", d20(15))
	a.h.roller.queue(15) // the second d20
	a.mustAnswer(t, a.caio, e, a.windowOf(t, a.caio, playv1.ReactionKind_REACTION_KIND_PROTECTION).GetId(), useAnswer(0))
	return a.ana, a.windowOf(t, a.ana, shieldKind).GetId()
}

// undoneWithNoPass is what differs after the same action is made and undone in a fight of its own, its question
// never answered.
func undoneWithNoPass(t *testing.T, tt passCase) []string {
	t.Helper()
	a, e := tt.fight(t)
	w := newUndoWatch(t, a)
	var before []string
	tt.strike(t, a, e, func() { before = w.picture(t) })
	a.undoLast(t, e)
	return difference(before, w.picture(t))
}

var heldRequest = regexp.MustCompile(`(reaction_holds\[[^\]]*\]\.request=).*`)

// acrossFights masks what two fights of their own differ in: the ids' numbers, and a hold's stored request, which has raw ids.
func acrossFights(diff []string) []string {
	out := slices.Clone(diff)
	for i, l := range out {
		out[i] = heldRequest.ReplaceAllString(l, "${1}<request>")
	}
	return unnumbered(out)
}

func TestAPassIsUndoneBeforeWhatOpenedItsQuestion(t *testing.T) {
	t.Parallel()
	for _, tt := range undonePasses {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a, e := tt.fight(t)
			w := newUndoWatch(t, a)
			var before []string
			passer, window := tt.strike(t, a, e, func() { before = w.picture(t) })
			asked := w.picture(t)
			a.mustAnswer(t, passer, e, window, passAnswer)
			a.undoLast(t, e)
			if d := difference(asked, w.picture(t)); len(d) != 0 {
				t.Errorf("after the undo of the pass, the difference from the open question = %q, want none", d)
			}
			a.undoLast(t, e)
			// A pass adds nothing: with it or without, the action undone differs the same from before it.
			if got, want := difference(before, w.picture(t)), undoneWithNoPass(t, tt); !slices.Equal(acrossFights(got), acrossFights(want)) {
				t.Errorf("after the second undo, the difference from before the action = %q, want %q", got, want)
			}
		})
	}
}

// A pass has no line of its own: the master's log offers its undo on one line, and after it on the damage's own.
func TestThePassOfARebukeIsOfferedOnOneLineOfTheMastersLog(t *testing.T) {
	t.Parallel()
	a, e := reactorFight(t, pactWarlock)
	passer, window := rebukeStrike(t, a, e, func() {})
	a.mustAnswer(t, passer, e, window, passAnswer)
	if got := offeredLines(t, a, a.master, e); len(got) != 1 {
		t.Errorf("lines offering the undo after the pass = %v, want one", got)
	}
	for _, u := range []*user{a.ana, a.caio, a.bia} {
		if got := offeredLines(t, a, u, e); len(got) != 0 {
			t.Errorf("a player is offered the undo on %v", got)
		}
	}
	a.undoLast(t, e)
	want := []playv1.CombatLogKind{playv1.CombatLogKind_COMBAT_LOG_KIND_ATTACK}
	if got := offeredLines(t, a, a.master, e); !slices.Equal(got, want) {
		t.Errorf("lines offering the undo of the damage = %v, want %v", got, want)
	}
}

// offeredLines are the kinds of the lines the user's log offers the undo on.
func offeredLines(t *testing.T, a *armed, u *user, e *playv1.Encounter) (kinds []playv1.CombatLogKind) {
	t.Helper()
	for _, en := range a.logEntries(t, u, e) {
		if en.GetUndoable() {
			kinds = append(kinds, en.GetKind())
		}
	}
	return kinds
}

// Passed, taken back, passed again with another key and taken back: the same picture, and the question waits from
// the undo.
func TestAPassMadeAgainIsUndoneAgain(t *testing.T) {
	t.Parallel()
	a, e := casterFight(t)
	w := newUndoWatch(t, a)
	passer, window := shieldStrike(false)(t, a, e, func() {})
	a.h.clock.advance(time.Minute)
	var first []string
	for i := range 2 {
		a.mustAnswer(t, passer, e, window, passAnswer)
		a.undoLast(t, e)
		var created time.Time
		if err := a.h.pool.QueryRow(t.Context(), `SELECT created_at FROM reaction_windows WHERE id = $1`, window).Scan(&created); err != nil {
			t.Fatalf("read the window: %v", err)
		}
		if off := a.h.clock.Now().Sub(created).Abs(); off > time.Second {
			t.Errorf("after undo %d the window waits since %v, want now", i+1, created)
		}
		if i == 0 {
			first = w.picture(t)
		}
	}
	if d := difference(first, w.picture(t)); len(d) != 0 {
		t.Errorf("after the second undo, the difference from after the first = %q, want none", d)
	}
}

// A pass that lets a held action go on leaves nothing to undo.
func TestAPassThatLetsAHeldActionGoOnLeavesNothingToUndo(t *testing.T) {
	t.Parallel()
	damageRoll := func(build func(*testing.T, *armed) *charactersv1.Character, key string, roll func(*playv1.RollAttackRequest), kind playv1.ReactionKind) func(*testing.T) {
		return func(t *testing.T) {
			t.Helper()
			a, e := reactorFight(t, build)
			hit := a.mustAttack(t, a.master, e, "Goblin", key, "Reator", roll)
			a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), typedDamage(6))
			passAndWantNoUndo(t, a, e, a.ana, kind)
		}
	}
	for name, run := range map[string]func(*testing.T){
		"Uncanny Dodge":    damageRoll(rogueFive, sword, d20(15), playv1.ReactionKind_REACTION_KIND_UNCANNY_DODGE),
		"Deflect Missiles": damageRoll(monkThree, shortBow, disadvantage(15), playv1.ReactionKind_REACTION_KIND_DEFLECT_MISSILES),
		"a maneuver that reduces": func(t *testing.T) {
			t.Helper()
			m := newManeuverTable(t, "4")
			e := m.passTo(t, m.castersFight(t, 1), "Capitão Goblin")
			m.h.roller.queue(4)
			hit := m.mustAttack(t, m.master, e, "Capitão Goblin", sword, "Pensantus", d20(19))
			m.mustDamage(t, m.master, e, hit.GetPendingDamage().GetId(), inAppDamage)
			passAndWantNoUndo(t, m.armed, e, m.ana, playv1.ReactionKind_REACTION_KIND_MANEUVER_REDUCE)
		},
		"Cutting Words": func(t *testing.T) {
			t.Helper()
			a, e := reactorFight(t, loreBard)
			bardWindow(t, a, e, 8)
			passAndWantNoUndo(t, a, e, a.ana, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run(t)
		})
	}
}

func passAndWantNoUndo(t *testing.T, a *armed, e *playv1.Encounter, u *user, kind playv1.ReactionKind) {
	t.Helper()
	a.mustAnswer(t, u, e, a.windowOf(t, u, kind).GetId(), passAnswer)
	if id := a.log(t, a.master, e).GetUndoableEventId(); id != "" {
		t.Errorf("the log offers the undo of %s after the pass, want nothing", id)
	}
}

// The answer to a Counterspell or a Cutting Words lets a held action go on or stops it: nothing older is offered or taken
// back through it.
func TestAnAnswerThatSettlesAHeldActionLeavesNothingToUndo(t *testing.T) {
	t.Parallel()
	counterspell := func(answer func(*playv1.AnswerReactionRequest)) func(*testing.T) {
		return func(t *testing.T) {
			t.Helper()
			a, e := mageFight(t)
			a.pensantusTurn(t, e)
			older := a.damageTheGoblin(t, e)
			if _, err := a.castMissile(t, e); err != nil {
				t.Fatalf("CastSpell() error = %v", err)
			}
			a.mustAnswer(t, a.master, e, a.windowOf(t, a.master, counterKind).GetId(), answer)
			a.wantNoUndoOf(t, e, older)
		}
	}
	cuttingWords := func(answer func(*playv1.AnswerReactionRequest)) func(*testing.T) {
		return func(t *testing.T) {
			t.Helper()
			a, e := reactorFight(t, loreBard)
			older := a.damageTheGoblin(t, e)
			a.mustAnswer(t, a.ana, e, bardWindow(t, a, e, 8).GetId(), answer)
			a.wantNoUndoOf(t, e, older)
		}
	}
	for name, run := range map[string]func(*testing.T){
		"Counterspell used":      counterspell(useAnswer(3)),
		"Counterspell let pass":  counterspell(passAnswer),
		"Cutting Words used":     cuttingWords(useTyped(5)),
		"Cutting Words let pass": cuttingWords(passAnswer),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run(t)
		})
	}
}

// damageTheGoblin is a damage the master can undo, and returns its event.
func (a *armed) damageTheGoblin(t *testing.T, e *playv1.Encounter) string {
	t.Helper()
	if _, err := a.adjustHP(t, e, "Goblin", damageHP(1)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	id := a.log(t, a.master, e).GetUndoableEventId()
	if id == "" {
		t.Fatal("the damage cannot be undone, want it offered before the held action")
	}
	return id
}

func (a *armed) wantNoUndoOf(t *testing.T, e *playv1.Encounter, older string) {
	t.Helper()
	if id := a.log(t, a.master, e).GetUndoableEventId(); id != "" {
		t.Errorf("the log offers the undo of %s after the answer, want nothing", id)
	}
	if err := a.undo(t, a.master, e, older); err == nil {
		t.Error("the damage before the held action was undone, want it refused")
	}
}

// The same key twice on a pass answers the same and writes one event.
func TestARetriedPassWritesOneEvent(t *testing.T) {
	t.Parallel()
	a, e := casterFight(t)
	passer, window := shieldStrike(false)(t, a, e, func() {})
	key := newKey()
	pass := func() *playv1.AnswerReactionResponse {
		return a.mustAnswer(t, passer, e, window, func(r *playv1.AnswerReactionRequest) {
			passAnswer(r)
			r.IdempotencyKey = key
		})
	}
	pass()
	pass()
	if n := a.countOf(t, `SELECT count(*) FROM session_events WHERE idempotency_key = $1 AND kind = $2`, key, eventReactionDeclined); n != 1 {
		t.Errorf("events of the pass = %d, want 1 reaction_declined", n)
	}
}

// The other players read nothing of a pass, neither after it nor after its undo (RN-10).
func TestAnotherPlayerReadsNothingOfAPassOrOfItsUndo(t *testing.T) {
	t.Parallel()
	a, e := casterFight(t)
	passer, window := shieldStrike(false)(t, a, e, func() {})
	a.mustAnswer(t, passer, e, window, passAnswer)
	wantNothingOfAPass(t, a, e, "after the pass")
	a.undoLast(t, e)
	wantNothingOfAPass(t, a, e, "after its undo")
}

func wantNothingOfAPass(t *testing.T, a *armed, e *playv1.Encounter, when string) {
	t.Helper()
	for _, u := range []*user{a.caio, a.bia} {
		got := a.get(t, u)
		if len(got.GetReactionWindows()) != 0 || len(got.GetReactionPrompts()) != 0 {
			t.Errorf("%s: a player reads windows %v prompts %v, want none", when, got.GetReactionWindows(), got.GetReactionPrompts())
		}
		if id := a.log(t, u, e).GetUndoableEventId(); id != "" {
			t.Errorf("%s: a player reads the undoable event %s", when, id)
		}
		for _, en := range a.logEntries(t, u, e) {
			if en.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_REACTION_WINDOW || en.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_REACTION || en.GetReactionTextPt() != "" {
				t.Errorf("%s: a player reads the reaction line %v", when, en)
			}
		}
	}
}

// The newest line may be a reaction's own: it offers the undo of the pass as any other line does.
func TestThePassAfterASaveIsOfferedOnTheSavesLine(t *testing.T) {
	t.Parallel()
	a, e := reactorFight(t, pactWarlock)
	a.concentrate(t, "Reator", webSpell)
	passer, window := rebukeStrike(t, a, e, func() {})
	save := a.windowOf(t, a.ana, concentrationSaveKind)
	if _, err := a.resolveConcentration(t, a.ana, e, save.GetId(), concentrationFace(20)); err != nil {
		t.Fatalf("ResolveConcentrationSave() error = %v", err)
	}
	a.mustAnswer(t, passer, e, window, passAnswer)
	want := []playv1.CombatLogKind{playv1.CombatLogKind_COMBAT_LOG_KIND_REACTION_WINDOW}
	if got := offeredLines(t, a, a.master, e); !slices.Equal(got, want) {
		t.Errorf("lines offering the undo after the pass = %v, want %v", got, want)
	}
	for _, u := range []*user{a.ana, a.caio, a.bia} {
		if got := offeredLines(t, a, u, e); len(got) != 0 {
			t.Errorf("a player is offered the undo on %v", got)
		}
	}
}
