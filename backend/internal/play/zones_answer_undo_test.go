package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The answer to the save of an area goes back with the action that asked it, with everything the answer ended and spent,
// and a trap that fired on the way keeps only its own (RN-37). These tests need the database (MEURPG_TEST_DATABASE_URL).

// caveAround is the cave around a party already made: its terrain, its NPCs and its map.
func caveAround(t *testing.T, a *armed) *cave {
	t.Helper()
	c := &cave{armed: a, terrain: &caveTerrain{}}
	a.h.svc.terrain = c.terrain
	c.goblins = a.master.sizedNPC(t, a.campaignID, "Goblin", 7, 12, rulesv1.CreatureSize_CREATURE_SIZE_SMALL)
	c.ogre = a.master.sizedNPC(t, a.campaignID, "Ogro", 59, 11, rulesv1.CreatureSize_CREATURE_SIZE_LARGE)
	c.squire = a.master.sizedNPC(t, a.campaignID, "Escudeiro", 11, 13, rulesv1.CreatureSize_CREATURE_SIZE_UNSPECIFIED)
	a.mapID = a.h.newMapOf(a.campaignID, 24, 1200, 800)
	if _, err := a.master.play.SetCurrentMap(t.Context(), connect.NewRequest(&playv1.SetCurrentMapRequest{CampaignId: a.campaignID, MapId: a.mapID})); err != nil {
		t.Fatalf("SetCurrentMap() error = %v", err)
	}
	return c
}

// wantAnswerBack runs act, which asks the save, and answer: the log still offers what act did, one undo gives back all
// that both did, and the action before is offered next.
func (a *armed) wantAnswerBack(t *testing.T, name string, act, answer func()) {
	t.Helper()
	w := newUndoWatch(t, a) // before the damage: the vitals it corrects would close the undo chain
	e := a.get(t, a.master)
	npc := slices.IndexFunc(e.GetCombatants(), func(o *playv1.Combatant) bool {
		return o.GetKind() == playv1.CombatantKind_COMBATANT_KIND_NPC && o.GetHitPointsCurrent() > 1
	})
	if _, err := a.adjustHP(t, e, e.GetCombatants()[npc].GetLabel(), damageHP(1)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	prior := lastUndoable(t, a)
	before := w.picture(t)
	act()
	asked := lastUndoable(t, a)
	answer()
	if got := lastUndoable(t, a); got != asked {
		t.Errorf("%s: after the answer the log offers %q, want the action that asked, %q", name, got, asked)
	}
	a.undoLast(t, e)
	after := w.picture(t)
	if left := noHeldRolls(withoutAnsweredWindows(difference(before, after), after)); len(left) != 0 {
		t.Errorf("%s: after one undo the combat differs from before by\n%s", name, strings.Join(left, "\n"))
	}
	if ws := a.windows(t, a.master); len(ws) != 0 {
		t.Errorf("%s: after the undo the master reads the questions %v", name, ws)
	}
	if got := lastUndoable(t, a); got != prior {
		t.Errorf("%s: after the undo the log offers %q, want the action before, %q", name, got, prior)
	}
}

// answerInApp has the player roll the open save in the app, with the faces the roller gives.
func (a *armed) answerInApp(t *testing.T, u *user, faces ...int) {
	t.Helper()
	w := a.windowOf(t, u, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil {
		t.Fatal("the player is asked no save")
	}
	a.h.roller.queue(faces...)
	if _, err := a.rollEffectSave(t, u, a.get(t, a.master), w.GetId(), func(r *playv1.RollEffectSaveRequest) {
		r.Roll = &playv1.RollEffectSaveRequest_RollInApp{RollInApp: true}
	}); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
}

// wantResistanceAnswerBack is wantAnswerBack where the answer spends the d4 of the Resistance Brisa holds on the label.
func (a *armed) wantResistanceAnswerBack(t *testing.T, name, label string, u *user, act func(), faces ...int) {
	t.Helper()
	a.mustAddEffect(t, a.get(t, a.master), resistanceKey, []string{label}, withCaster(t, a, "Brisa"))
	a.wantAnswerBack(t, name, act, func() {
		a.answerInApp(t, u, faces...)
		if cardOf(t, byLabel(t, a.get(t, a.master), label), resistanceKey) != nil || a.concentrationAs(t, a.master, "Brisa") != "" {
			t.Fatal("the save did not spend Resistance")
		}
	})
}

func TestUndoOfAWalkIntoAWebGivesBackTheResistanceTheSaveSpent(t *testing.T) {
	t.Parallel()
	c, e := webWalkCave(t)
	c.thinWeb(t)
	c.passTo(t, e, "Toren")
	c.wantResistanceAnswerBack(t, "a walk into a web", "Toren", c.caio, func() { c.walk(t, c.caio, "Toren", 17, 7) }, 1, 4)
}

// The save passes: the d4 it spent was the cast's only effect, so Brisa stops concentrating, and the undo gives back both.
func TestUndoOfAWalkGivesBackTheCastAPassedSaveEnded(t *testing.T) {
	t.Parallel()
	c, e := webWalkCave(t)
	c.thinWeb(t)
	c.passTo(t, e, "Toren")
	c.mustAddEffect(t, c.get(t, c.master), resistanceKey, []string{"Toren"}, withCaster(t, c.armed, "Brisa"))
	if c.concentrationAs(t, c.master, "Brisa") == "" {
		t.Fatal("Brisa does not concentrate on the Resistance")
	}
	c.wantAnswerBack(t, "a passed save that ends a cast",
		func() { c.walk(t, c.caio, "Toren", 17, 7) },
		func() {
			c.answerInApp(t, c.caio, 20, 4)
			c.wantWebbed(t, "Toren", false)
			if cardOf(t, byLabel(t, c.get(t, c.master), "Toren"), resistanceKey) != nil || c.concentrationAs(t, c.master, "Brisa") != "" {
				t.Fatal("the passed save did not end the cast")
			}
		})
}

func TestUndoOfAPushIntoAnAreaGivesBackTheResistanceTheSaveSpent(t *testing.T) {
	t.Parallel()
	a, e := npcGreaseFight(t)
	a.wantResistanceAnswerBack(t, "a push into Grease", "Ragna", a.caio, func() { a.answerAsMaster(t, e) }, 1, 2)
}

func TestUndoOfACastGivesBackTheResistanceTheSaveOfItsAreaSpent(t *testing.T) {
	t.Parallel()
	c := entangleCave(t)
	c.entangleFight(t)
	c.mustMove(t, c.master, "Ogro", 18, 7)
	c.wantResistanceAnswerBack(t, "an Entangle", "Toren", c.caio, func() {
		c.h.roller.queue(5) // the ogre's save
		c.mustCastArea(t, c.caio, "Toren", entangleKey, slotOfLevel(1), at(17, 7), nil)
	}, 1, 2)
}

// paidSave is a party whose Pensantus pays something on the roll of a save.
type paidSave struct {
	a *armed
	// ready gives Pensantus what the roll pays, pay answers the save and spends it, spent says it is gone.
	ready func(t *testing.T, e *playv1.Encounter)
	pay   func(t *testing.T, e *playv1.Encounter, windowID string)
	spent func(t *testing.T) bool
}

// webOfAWeaver is the party in the cave, Pensantus on turn three squares short of a thin web a wizard NPC laid.
func webOfAWeaver(t *testing.T, a *armed) (*cave, *playv1.Encounter) {
	t.Helper()
	c := caveAround(t, a)
	weaver := a.master.createSheet(t, a.campaignID, "Tecelã", charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, &charactersv1.FullSheet{
		BaseScores: abilities(10, 12, 12, 16, 10), RaceKey: "race:human", Classes: []*charactersv1.ClassLevel{classLevel("class:wizard", 3, "")},
		KnownSpellKeys: []string{webKey}, PreparedSpellKeys: []string{webKey},
	})
	c.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: c.ogre.GetId()}, {CharacterId: c.goblins.GetId()}, {CharacterId: weaver.GetId()}},
		npcRolls: []int{2, 2, 20},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 5},
		reveal:   []string{"Ogro", "Goblin", "Tecelã"},
		at:       map[string][2]int32{"Toren": {5, 7}, "Pensantus": {12, 7}, "Brisa": {3, 7}, "Ogro": {7, 7}, "Goblin": {20, 7}, "Tecelã": {9, 7}},
	})
	c.mustCastArea(t, c.master, "Tecelã", webKey, slotOfLevel(2), at(16, 7), nil)
	c.thinWeb(t)
	e := c.passTo(t, c.get(t, c.master), "Pensantus")
	return c, e
}

var paidSaves = []struct {
	name  string
	build func(t *testing.T) paidSave
}{
	{"a Bardic Inspiration die", func(t *testing.T) paidSave {
		t.Helper()
		a := newCasters(t)
		return paidSave{
			a:     a,
			ready: func(t *testing.T, e *playv1.Encounter) { t.Helper(); a.giveDieFrom(t, "Pensantus", "Brisa", e) },
			pay: func(t *testing.T, e *playv1.Encounter, windowID string) {
				t.Helper()
				res, err := a.rollEffectSave(t, a.ana, e, windowID, effectSaveFace(3))
				if err != nil {
					t.Fatalf("RollEffectSave() error = %v", err)
				}
				if _, err := a.answerOutside(t, a.ana, res.GetHeldRollOffer().GetHoldId(), true, false, 2); err != nil {
					t.Fatalf("AnswerOutsideInspiration() error = %v", err)
				}
			},
			spent: func(t *testing.T) bool {
				t.Helper()
				return byLabel(t, a.get(t, a.ana), "Pensantus").GetInspirationDie() == nil
			},
		}
	}},
	{"a reroll rule's use", func(t *testing.T) paidSave {
		t.Helper()
		r := d20RerollParty(t, true, d20RerollEffects("2", 2, "1"), "", "Pensantus")
		return paidSave{
			a: r.armed,
			pay: func(t *testing.T, e *playv1.Encounter, windowID string) {
				t.Helper()
				res, err := r.rollEffectSave(t, r.ana, e, windowID, effectSaveFace(2))
				if err != nil {
					t.Fatalf("RollEffectSave() error = %v", err)
				}
				r.rolledAgain(t, r.ana, res.GetHeldRollOffer(), 3)
			},
			spent: func(t *testing.T) bool { t.Helper(); return r.leftOf(t, r.pens, rerollUses) == 1 },
		}
	}},
	{"Indomitable", func(t *testing.T) paidSave {
		t.Helper()
		a := multiclassTable(t)
		return paidSave{
			a: a,
			pay: func(t *testing.T, e *playv1.Encounter, windowID string) {
				t.Helper()
				res, err := a.rollEffectSave(t, a.ana, e, windowID, effectSaveFace(5))
				if err != nil {
					t.Fatalf("RollEffectSave() error = %v", err)
				}
				a.h.roller.queue(17)
				if _, err := a.answerHeldRoll(t, a.ana, res.GetHeldRollOffer().GetHoldId(), indomitableAnswer(true, 0)); err != nil {
					t.Fatalf("AnswerHeldRoll() error = %v", err)
				}
			},
			spent: a.indomitableSpent,
		}
	}},
	{"a maneuver's die", func(t *testing.T) paidSave {
		t.Helper()
		g := newRollDiceTable(t, &rulesv1.TableFeature{NamePt: "Esquiva Firme", DescPt: []string{"Um dado."}, Effects: []*rulesv1.TableEffect{
			{Type: "superiority_die", Applies: rules.ManeuverSave, Resource: rollDiceUses, Value: "6", Ability: "dex"},
		}})
		var dodge string
		for _, d := range g.pens.GetDerived().GetRollDice() {
			if d.GetApplies() == rules.ManeuverSave && d.GetAbility() == "dex" {
				dodge = d.GetKey()
			}
		}
		return paidSave{
			a: g.armed,
			pay: func(t *testing.T, e *playv1.Encounter, windowID string) {
				t.Helper()
				g.h.roller.queue(1, 2)
				if _, err := g.rollEffectSave(t, g.ana, e, windowID, func(r *playv1.RollEffectSaveRequest) {
					r.Roll, r.ManeuverKey = &playv1.RollEffectSaveRequest_RollInApp{RollInApp: true}, dodge
				}); err != nil {
					t.Fatalf("RollEffectSave() error = %v", err)
				}
			},
			spent: func(t *testing.T) bool { t.Helper(); return g.usesLeft(t) == 1 },
		}
	}},
}

// The Inspiration and the Legendary Resistance have their tests beside the walks (zones_caught_undo_test.go).
func TestUndoOfAWalkGivesBackWhatTheRollOfItsSavePaid(t *testing.T) {
	t.Parallel()
	for _, tt := range paidSaves {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := tt.build(t)
			c, e := webOfAWeaver(t, p.a)
			if p.ready != nil {
				p.ready(t, e)
			}
			p.a.wantAnswerBack(t, tt.name,
				func() { c.walk(t, c.ana, "Pensantus", 15, 7) },
				func() {
					w := p.a.windowOf(t, p.a.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
					if w == nil {
						t.Fatal("Pensantus's player is asked no save")
					}
					p.pay(t, p.a.get(t, p.a.master), w.GetId())
					if !p.spent(t) {
						t.Fatal("the answer spent nothing")
					}
				})
		})
	}
}

// pendingOn counts the damages that wait on the creature.
func (c *cave) pendingOn(t *testing.T, label string) int {
	t.Helper()
	return c.countOf(t, `SELECT count(*) FROM pending_damages WHERE target_id = $1`, c.id(t, label))
}

// The beam catches Pensantus on the way to a pit whose area hurts a goblin too: the pit's firing and the walk are undone
// one after the other, each whole.
func TestUndoOfAWalkThroughABeamOntoATrapThatHurtsAnother(t *testing.T) {
	t.Parallel()
	c := druidCave(t)
	r := newTrapRigOn(t, c)
	trap := r.trap(t, "Fosso", 16, 7, pit("1d6"), func(s *mapsv1.TrapSpec) { s.NoticeDc, s.AreaSize = 25, 3 })
	e := c.zoneFight(t)
	c.mustMove(t, c.master, "Goblin", 17, 7)
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(14, 7), nil)
	c.passTo(t, e, "Pensantus")
	w := newUndoWatch(t, c.armed)
	if _, err := c.adjustHP(t, c.get(t, c.master), "Ogro", damageHP(1)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	prior := lastUndoable(t, c.armed)
	before := w.picture(t)
	goblin, _, _ := c.hp(t, "Goblin")
	hurt := func() bool {
		cur, _, _ := c.hp(t, "Goblin")
		return cur != goblin || c.pendingOn(t, "Goblin") != 0
	}

	c.h.roller.queue(4, 4)
	c.walk(t, c.ana, "Pensantus", 16, 7)
	asked := func() bool { return c.windowOf(t, c.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) != nil }
	if !asked() || !hurt() {
		t.Fatalf("the walk: a save asked = %v, the goblin hurt = %v, want both", asked(), hurt())
	}
	c.undoLast(t) // the trap
	if hurt() || c.pendingOn(t, "Pensantus") != 0 || !asked() {
		t.Errorf("after the trap's undo: the goblin hurt = %v, %d damages on Pensantus, a save asked = %v; want the save alone",
			hurt(), c.pendingOn(t, "Pensantus"), asked())
	}
	if got := r.point(t, r.master, trap.GetId()).GetTrap().GetState(); got != mapsv1.TrapState_TRAP_STATE_ARMED {
		t.Errorf("after the trap's undo the pit is %v, want armed", got)
	}
	c.undoLast(t) // the walk
	after := w.picture(t)
	if diff := withoutAnsweredWindows(difference(before, after), after); len(diff) != 0 {
		t.Errorf("after both undos the combat differs from before by\n%s", strings.Join(diff, "\n"))
	}
	if got := lastUndoable(t, c.armed); got != prior {
		t.Errorf("after both undos the log offers %q, want the action before, %q", got, prior)
	}
}

// Pensantus, invisible by his own concentration, teleports onto a pit: the cast ends the invisibility. The undo of the pit
// gives nothing of the cast back, and the undo of the cast gives back all of it.
func TestUndoOfATrapLeavesWhatTheTeleportOntoItEnded(t *testing.T) {
	t.Parallel()
	const invisibility = "spell:invisibility"
	c := newMistyCave(t)
	r := newTrapRigOn(t, c)
	trap := r.trap(t, "Fosso", 8, 7, pit("1d6"), func(s *mapsv1.TrapSpec) { s.NoticeDc = 25 })
	e := c.areaFight(t)
	c.mustAddEffect(t, e, invisibility, []string{"Pensantus"}, withCaster(t, c.armed, "Pensantus"))
	w := newUndoWatch(t, c.armed)
	if _, err := c.adjustHP(t, c.get(t, c.master), "Goblin 1", damageHP(1)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	prior := lastUndoable(t, c.armed)
	before := w.picture(t)

	c.h.roller.queue(4)
	if _, err := c.misty(t, c.ana, at(8, 7)); err != nil {
		t.Fatalf("CastSpell(Misty Step) error = %v", err)
	}
	ended := func() bool {
		return c.concentrationAs(t, c.master, "Pensantus") == "" && cardOf(t, byLabel(t, c.get(t, c.master), "Pensantus"), invisibility) == nil
	}
	if !ended() || c.pendingOn(t, "Pensantus") != 1 {
		t.Fatalf("the cast: the invisibility ended = %v with %d damages, want it ended and the pit's damage", ended(), c.pendingOn(t, "Pensantus"))
	}
	c.undoLast(t) // the trap
	if !ended() || c.pendingOn(t, "Pensantus") != 0 {
		t.Errorf("after the trap's undo: the invisibility ended = %v with %d damages, want it still ended and no damage", ended(), c.pendingOn(t, "Pensantus"))
	}
	if got := c.squareOf(t, c.master, "Pensantus"); got != [2]int32{8, 7} || !c.who(t, c.master, "Pensantus").GetBonusActionUsed() {
		t.Errorf("after the trap's undo Pensantus is at %v, want the cast left as it was", got)
	}
	if got := r.point(t, r.master, trap.GetId()).GetTrap().GetState(); got != mapsv1.TrapState_TRAP_STATE_ARMED {
		t.Errorf("after the trap's undo the pit is %v, want armed", got)
	}
	c.undoLast(t) // the cast
	if diff := difference(before, w.picture(t)); len(diff) != 0 {
		t.Errorf("after both undos the combat differs from before by\n%s", strings.Join(diff, "\n"))
	}
	if got := lastUndoable(t, c.armed); got != prior {
		t.Errorf("after both undos the log offers %q, want the action before, %q", got, prior)
	}
}

// Pensantus, hidden, teleports onto a pit: the cast gives him away. The undo of the pit leaves him in sight, and the undo
// of the cast hides him again.
func TestUndoOfATrapLeavesTheCasterTheTeleportRevealedInSight(t *testing.T) {
	t.Parallel()
	c := newMistyCave(t)
	newTrapRigOn(t, c).trap(t, "Fosso", 8, 7, pit("1d6"), func(s *mapsv1.TrapSpec) { s.NoticeDc = 25 })
	e := c.areaFight(t)
	c.execSQL(t, `INSERT INTO combat_hiding (hider_id, observer_id, encounter_id, noticed, total, passive, created_at)
		VALUES ($1, $2, $3, false, 20, 10, now())`, c.id(t, "Pensantus"), c.id(t, "Goblin 1"), e.GetId())
	hidden := func() bool {
		return c.countOf(t, `SELECT count(*) FROM combat_hiding WHERE hider_id = $1`, c.id(t, "Pensantus")) != 0
	}

	c.h.roller.queue(4)
	if _, err := c.misty(t, c.ana, at(8, 7)); err != nil {
		t.Fatalf("CastSpell(Misty Step) error = %v", err)
	}
	if hidden() {
		t.Fatal("the cast left Pensantus hidden")
	}
	c.undoLast(t) // the trap
	if hidden() {
		t.Error("the undo of the trap hid Pensantus again, want the cast left as it was")
	}
	c.undoLast(t) // the cast
	if !hidden() {
		t.Error("the undo of the cast left Pensantus in sight")
	}
}

// An invisible Mage counterspells a Misty Step onto a pit and fails the check: casting ends its invisibility before the
// held step is taken, and the pit fires in the step. The answer closes the chain.
func TestACounterspellThatFailsLetsTheTeleportFireTheTrap(t *testing.T) {
	t.Parallel()
	c := newCaveWith(t, 7, []string{mistyStep})
	newTrapRigOn(t, c).trap(t, "Fosso", 8, 7, pit("1d6"), func(s *mapsv1.TrapSpec) { s.NoticeDc = 25 })
	e := c.mageAtTheCave(t)
	c.mustAddEffect(t, e, "spell:invisibility", []string{"Mago"}, withCaster(t, c.armed, "Mago"))
	res, err := c.castArea(t, c.ana, "Pensantus", mistyStep, slotOfLevel(4), nil, nil, func(r *playv1.CastSpellRequest) { r.Destination = at(8, 7) })
	if err != nil || res.GetCast() != nil {
		t.Fatalf("CastSpell(Misty Step) = %v, %v, want a held cast", res.GetCast(), err)
	}
	w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_COUNTERSPELL)
	if w == nil {
		t.Fatal("the Mage is not offered Counterspell")
	}
	c.h.roller.queue(1, 4) // the check, then the pit
	c.mustAnswer(t, c.master, e, w.GetId(), func(r *playv1.AnswerReactionRequest) {
		useAnswer(3)(r)
		r.Roll = &playv1.AnswerReactionRequest_RollInApp{RollInApp: true}
	})
	if got := c.squareOf(t, c.master, "Pensantus"); got != [2]int32{8, 7} || c.concentrationAs(t, c.master, "Mago") != "" || c.pendingOn(t, "Pensantus") != 1 {
		t.Fatalf("after the answer Pensantus is at %v with %d damages, want the step taken and the pit fired", got, c.pendingOn(t, "Pensantus"))
	}
	for kind, want := range map[string]int{eventSpellCast: 2, eventTrapTriggered: 1} { // the cast as it was held, and as it was taken
		if n := c.countOf(t, `SELECT count(*) FROM session_events WHERE kind = $1`, kind); n != want {
			t.Errorf("%d %s events, want %d", n, kind, want)
		}
	}
	if n := c.countOf(t, `SELECT count(DISTINCT actor_user_id) FROM session_events WHERE kind IN ($1, $2)`, eventSpellCast, eventTrapTriggered); n != 1 {
		t.Errorf("%d users are the authors of the cast and its firing, want the player alone, not the master who answered", n)
	}
	if got := c.log(t, c.master, e).GetUndoableEventId(); got != "" {
		t.Errorf("the log offers %q after a used Counterspell, want nothing", got)
	}
}
