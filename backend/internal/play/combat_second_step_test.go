package play

import (
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// What a reaction already set going goes on when its reactor can no longer react (RN-31; SRD 5.1, "Reactions" and "Incapacitated"):
// a spell cast is cast, so the saving throw it asks is still owed and its damage lands; a further choice that is a new act of the
// reactor (throwing a caught missile back) is not offered to a creature that cannot act.

// rebukeCast is a Hellish Rebuke of a warlock's pact slot, with the aggressor's save still to roll.
func rebukeCast(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a, e := reactorFight(t, pactWarlock)
	w := hurtReator(t, a, e)
	res := a.mustAnswer(t, a.ana, e, w.GetId(), useWith(func(r *playv1.AnswerReactionRequest) {
		r.Slot = &playv1.SpellSlot{Level: 2, Pact: true}
	}))
	if res.GetResult().GetNextWindowId() != w.GetId() {
		t.Fatalf("the result = %v, want the window to go on to the Goblin's save", res.GetResult())
	}
	return a, e
}

// The caster is stunned, or falls to 0 hit points, between the cast and the save: the save is asked, the fire (3d10 = 8 + 9 + 7 = 24)
// lands halved on a save (12), and the slot and the reaction are spent once.
func TestHellishRebukeAlreadyCastLandsWhenItsCasterCanNoLongerReact(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		disarm func(t *testing.T, a *armed, e *playv1.Encounter)
	}{
		{"stunned", func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.setConditions(t, e, "Reator", "condition:stunned")
		}},
		{"at 0 hit points", func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			if _, err := a.master.play.AdjustCharacterVitals(t.Context(), connect.NewRequest(&playv1.AdjustCharacterVitalsRequest{
				CampaignId: a.campaignID, CharacterId: a.pens.GetId(), IdempotencyKey: newKey(),
				ExpectedRevision: a.master.revisionOf(t, a.campaignID, a.pens.GetId()), HitPointsCurrent: proto.Int32(0),
			})); err != nil {
				t.Fatalf("AdjustCharacterVitals(Reator) error = %v", err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, e := rebukeCast(t)
			tc.disarm(t, a, e)
			a.setConditions(t, e, "Goblin", "condition:poisoned") // one more change of the combat, which settles the windows
			a.wantTheRebukeToLand(t, e)
		})
	}
}

// wantTheRebukeToLand answers the Goblin's save (a typed 20) and checks the fire lands and the costs are paid once.
func (a *armed) wantTheRebukeToLand(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	save := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_HELLISH_REBUKE)
	if save == nil || !save.GetSecondStep() {
		t.Fatalf("the master's window = %v, want the Goblin's save still asked", save)
	}
	before, _, _ := a.hp(t, "Goblin")
	a.h.roller.queue(8, 9, 7)
	done := a.mustAnswer(t, a.master, e, save.GetId(), typedAnswer(20))
	if r := done.GetResult().GetHellishRebuke(); !r.GetSaved() || r.GetDamage() != 12 {
		t.Errorf("the result = %v, want a saved throw and 12 of 24 fire", r)
	}
	if after, _, _ := a.hp(t, "Goblin"); after != max(before-12, 0) {
		t.Errorf("the Goblin has %d hit points, want %d - 12 (never below 0)", after, before)
	}
	if used := a.vitals(t, a.pens).GetPactSlots().GetUsed(); used != 1 {
		t.Errorf("pact slots used = %d, want 1", used)
	}
	if !a.reactionUsedBy(t, "Reator") {
		t.Error("the Reator's reaction is not spent")
	}
}

// caughtArrow is the monk who reduced the Goblin's arrow to 0 (8 damage against 8 + 3 + 3) and may throw it back.
type caughtArrow struct {
	*armed
	e                 *playv1.Encounter
	windowID, pending string
}

func newCaughtArrow(t *testing.T) *caughtArrow {
	t.Helper()
	a, e := reactorFight(t, monkThree)
	hit := a.mustAttack(t, a.master, e, "Goblin", shortBow, "Reator", disadvantage(15))
	a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), typedDamage(6))
	w := a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_DEFLECT_MISSILES)
	res := a.mustAnswer(t, a.ana, e, w.GetId(), typedAnswer(8))
	if !res.GetResult().GetDeflectMissiles().GetThrowBackAvailable() {
		t.Fatalf("the result = %v, want the throw back offered", res.GetResult())
	}
	return &caughtArrow{armed: a, e: e, windowID: w.GetId(), pending: hit.GetPendingDamage().GetId()}
}

// arrowState is what the damage and the reaction are.
type arrowState struct {
	status       string
	amount       int32
	reactionUsed bool
	kiUsed       int32
}

func (c *caughtArrow) state(t *testing.T) arrowState {
	t.Helper()
	status, amount := c.pendingOf(t, c.pending)
	ki, _ := resourceUsed(c.vitals(t, c.pens), "ki")
	return arrowState{status, amount, c.reactionUsedBy(t, "Reator"), ki}
}

// undoTheDamage takes back the last action and returns the state and the refusal's code.
func (c *caughtArrow) undoTheDamage(t *testing.T) (arrowState, connect.Code) {
	t.Helper()
	err := c.undo(t, c.master, c.e, c.log(t, c.master, c.e).GetUndoableEventId())
	var code connect.Code
	if err != nil {
		code = connect.CodeOf(err)
	}
	return c.state(t), code
}

// A monk stunned before answering the throw back is offered nothing more: no window, no damage, no throw, and the damage is undone as
// after "Guardar a flecha".
func TestAStunnedMonkKeepsTheCaughtArrowWithoutAThrowBack(t *testing.T) {
	t.Parallel()
	stunned := newCaughtArrow(t)
	stunned.setConditions(t, stunned.e, "Reator", "condition:stunned")
	if w := stunned.windowOf(t, stunned.master, playv1.ReactionKind_REACTION_KIND_DEFLECT_MISSILES); w != nil {
		t.Errorf("the window is open: %v", w)
	}
	if got := stunned.state(t); got.status != "rolled" || got.amount != 0 || got.kiUsed != 0 {
		t.Errorf("the state = %+v, want the damage rolled for 0 and no ki spent", got)
	}
	_, err := stunned.throwBack(t, stunned.ana, stunned.e, stunned.windowID, "Reator", "Goblin", disadvantage(15))
	wantBlockedBy(t, "the throw back of a stunned monk", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOT_YOUR_TURN_TO_ANSWER)

	kept := newCaughtArrow(t)
	kept.mustAnswer(t, kept.ana, kept.e, kept.windowID, passAnswer)
	keptState, keptCode := kept.undoTheDamage(t)

	stunned.undoLast(t, stunned.e) // the stun
	gotState, gotCode := stunned.undoTheDamage(t)
	if gotState != keptState || gotCode != keptCode {
		t.Errorf("after the undo the state = %+v with code %v, want %+v with %v as after keeping the arrow", gotState, gotCode, keptState, keptCode)
	}
}

// The server keeping the arrow of a monk who cannot act tells why the prompt went, once, to the monk's player and the master; the
// player's own "Guardar a flecha" tells no reason.
func TestKeepingTheArrowForAStunnedMonkSaysWhyThePromptWent(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name               string
		keep               func(t *testing.T, c *caughtArrow)
		byItself           bool
		toPlayer, toMaster string
	}{
		{"stunned", func(t *testing.T, c *caughtArrow) {
			t.Helper()
			c.setConditions(t, c.e, "Reator", "condition:stunned")
		}, true, "Defletir Projéteis fechou. Você não pode reagir agora.", "Defletir Projéteis de Reator fechou: não pode reagir."},
		{"the player keeps it", func(t *testing.T, c *caughtArrow) {
			t.Helper()
			c.mustAnswer(t, c.ana, c.e, c.windowID, passAnswer)
		}, false, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := newCaughtArrow(t)
			master := listen(t, c.h, c.campaignID, c.master.id, true)
			ana := listen(t, c.h, c.campaignID, c.ana.id, false)
			caio := listen(t, c.h, c.campaignID, c.caio.id, false)
			tc.keep(t, c)
			c.wantClosedNote(t, "the master", master, tc.byItself, tc.toMaster)
			c.wantClosedNote(t, "the monk's player", ana, tc.byItself, tc.toPlayer)
			for _, ev := range caio.heard(t, c.h) {
				if ev.GetReactionWindowClosed() != nil {
					t.Errorf("another player heard a window closed: %v", ev)
				}
			}
		})
	}
}

// wantClosedNote checks s heard one closed event of the arrow's window, with the given note.
func (c *caughtArrow) wantClosedNote(t *testing.T, who string, s heardBy, byItself bool, text string) {
	t.Helper()
	var closed []*playv1.WatchGameSessionResponse_ReactionWindowClosed
	for _, ev := range s.heard(t, c.h) {
		if n := ev.GetReactionWindowClosed(); n != nil {
			closed = append(closed, n)
		}
	}
	if len(closed) != 1 || closed[0].GetWindowId() != c.windowID || closed[0].GetClosedByItself() != byItself || closed[0].GetTextPt() != text {
		t.Errorf("%s heard %v, want one closed event of the window with closed_by_itself=%v and the text %q", who, closed, byItself, text)
	}
}
