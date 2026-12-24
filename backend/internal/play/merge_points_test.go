package play

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// A condition that a creature is barred from taking does nothing at all: no condition, nobody falls and the
// concentration stays. These tests need the database.
func TestABarredConditionFromACreatureKeepsTheConcentrationAndDropsNobody(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 2)
	added := a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Hidden = "monster:stone-golem", 1, new(false)
	})
	id := added.GetCombatantIds()[0]
	golem := byLabelID(t, a.get(t, a.master), id)
	a.concentrate(t, golem, huntersMark)
	a.coreInTx(t, e.GetId(), func(ctx context.Context, c *combatTx) error {
		cs, err := c.q.ListCombatants(ctx, c.enc.ID)
		if err != nil {
			return err
		}
		who, _ := combatantByID(cs, id)
		var source playdb.Combatant
		for _, x := range cs {
			if x.ID != id {
				source = x
				break
			}
		}
		h := &castHit{}
		if err := a.h.svc.giveConditionFrom(ctx, c, source, who, "condition:paralyzed", h); err != nil {
			return err
		}
		if h.CondSet || h.NoEffectWhy != whyImmune || len(c.fell) != 0 {
			t.Errorf("set %v, why %q, fell %v; want refused with %q and nobody down", h.CondSet, h.NoEffectWhy, c.fell, whyImmune)
		}
		return nil
	})
	if got := a.concentrationAs(t, a.master, golem); got != huntersMark {
		t.Errorf("the immune golem concentrates on %q, want %q", got, huntersMark)
	}
}

// A concentration save the master asks for counts Bless or Bane once, rolled at once or answered through the owner's
// window with the d20 and the die typed or rolled by the app; Guidance is for checks and the save neither adds nor spends it.
func TestAnAskedConcentrationSaveCountsBlessAndBaneOnce(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, effect string
		delta        int32
	}{{"bless", blessKey, 3}, {"bane", baneKey, -3}, {"guidance", "spell:guidance", 0}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := newCasters(t)
			e := a.closeFight(t)
			a.concentrate(t, "Goblin", webSpell)
			a.concentrate(t, "Pensantus", webSpell)
			s := blessedSaves{armed: a, e: e, effect: tc.effect, delta: tc.delta}
			npc, typed, app := s.atOnce(t), s.window(t, true), s.window(t, false)
			a.mustAddEffect(t, e, tc.effect, []string{"Goblin", "Pensantus"}, func(r *playv1.AddLastingEffectRequest) {
				withCaster(t, a, "Brisa")(r)
				a.rounds(t, 10, "Brisa")(r)
			})
			for road, got := range map[string][2]int32{"rolled at once": {npc, s.atOnce(t)}, "typed": {typed, s.window(t, true)}, "the app's die": {app, s.window(t, false)}} {
				if got[1]-got[0] != tc.delta {
					t.Errorf("%s: the total went from %d to %d, want %+d", road, got[0], got[1], tc.delta)
				}
			}
			if len(a.effectsOf(t, a.get(t, a.master), "Pensantus", tc.effect)) != 1 {
				t.Errorf("the save spent %s", tc.effect)
			}
		})
	}
}

// blessedSaves is a fight whose concentration saves the master asks for, with an effect that may move their total by delta.
type blessedSaves struct {
	*armed
	e      *playv1.Encounter
	effect string
	delta  int32
}

// rollsADie says the save of the combatant rolls the effect's die.
func (s blessedSaves) rollsADie(t *testing.T, label string) bool {
	t.Helper()
	return s.delta != 0 && len(s.effectsOf(t, s.get(t, s.master), label, s.effect)) > 0
}

// atOnce is the total of the Goblin's save, rolled when asked.
func (s blessedSaves) atOnce(t *testing.T) int32 {
	t.Helper()
	s.h.roller.queue(20)
	if s.rollsADie(t, "Goblin") {
		s.h.roller.queue(3)
	}
	res, err := s.askConcentration(t, s.master, s.e, "Goblin", 10, newKey())
	if err != nil || res.GetRoll() == nil {
		t.Fatalf("AskConcentrationSave(Goblin) = %v, %v; want a roll", res, err)
	}
	return res.GetRoll().GetTotal()
}

// window is the total of Pensantus's save, answered through its owner's window with the faces typed or rolled by the app.
func (s blessedSaves) window(t *testing.T, typed bool) int32 {
	t.Helper()
	if _, err := s.askConcentration(t, s.master, s.e, "Pensantus", 10, newKey()); err != nil {
		t.Fatalf("AskConcentrationSave(Pensantus) error = %v", err)
	}
	w := s.windowOf(t, s.ana, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
	if w == nil {
		t.Fatalf("Pensantus's windows = %v, want a concentration save", s.windows(t, s.ana))
	}
	res, err := s.resolveConcentration(t, s.ana, s.e, w.GetId(), s.faces(s.rollsADie(t, "Pensantus"), typed))
	if err != nil {
		t.Fatalf("ResolveConcentrationSave() error = %v", err)
	}
	return res.GetResult().GetSave().GetTotal()
}

// faces answers a save with a 20, and a 3 on the effect's die when it rolls one.
func (s blessedSaves) faces(die, typed bool) func(*playv1.ResolveConcentrationSaveRequest) {
	return func(r *playv1.ResolveConcentrationSaveRequest) {
		if typed {
			r.Roll = &playv1.ResolveConcentrationSaveRequest_D20Face{D20Face: 20}
			if die {
				r.ExtraDieFaces = []int32{3}
			}
			return
		}
		s.h.roller.queue(20)
		if die {
			s.h.roller.queue(3)
		}
		r.Roll = &playv1.ResolveConcentrationSaveRequest_RollInApp{RollInApp: true}
	}
}

// A creature its owner commands stands up on the owner's turn and not outside it, and its owner's concentration ending
// leaves it on the table, seated after its owner.
func TestCannonStandsUpOnItsOwnersTurnAndOutlivesItsOwnersConcentration(t *testing.T) {
	t.Parallel()
	c := newOrdered(t, false)
	c.concentrate(t, cannonOwner, webSpell)
	c.setConditions(t, c.e, cannonOwner, cmdIncapacitated)
	if got := c.concentrationAs(t, c.master, cannonOwner); got != "" {
		t.Errorf("the incapacitated owner concentrates on %q", got)
	}
	c.wantSeats(t, "after the concentration ended", cannonOwner, "Canhão", "Sálvia", "Toren", "Goblin")
	c.setConditions(t, c.e, cannonOwner)
	c.setConditions(t, c.e, "Canhão", cmdProne)
	if _, err := c.standUp(t, c.ana, c.e, "Canhão"); err != nil {
		t.Fatalf("StandUp(cannon) on its owner's turn error = %v", err)
	}
	if hasCondition(c.get(t, c.master), t, "Canhão", cmdProne) {
		t.Error("the cannon is still prone")
	}
	e := c.passTo(t, c.e, "Toren")
	c.setConditions(t, e, "Canhão", cmdProne)
	_, err := c.standUp(t, c.master, e, "Canhão")
	wantBlockedBy(t, "standing up outside the owner's turn", err, blockedNotTurn)
}

// A creature its owner commands fires the trap it walks into on the owner's turn, and stops there.
func TestCannonWalksIntoATrapOnItsOwnersTurn(t *testing.T) {
	t.Parallel()
	c := newOrdered(t, false)
	r := newTrapRigOn(t, &cave{armed: c.armed})
	spec := aTrap()
	pit("1d6")(spec)
	// The command fixture's map is 20 squares of 50 px on 1000 x 500 px, not the cave's.
	if _, err := r.mc(r.master).CreateMapPoint(t.Context(), connect.NewRequest(&mapsv1.CreateMapPointRequest{
		CampaignId: r.campaignID, MapId: r.mapID, Kind: mapsv1.MapPointKind_MAP_POINT_KIND_TRAP, Name: "Fosso Dourado", Description: "um fosso", Trap: spec,
		XBp: ((cannonStartCol+1)*50 + 25) * 10000 / imageWidth, YBp: (cannonStartLine*50 + 25) * 10000 / imageHeight,
	})); err != nil {
		t.Fatalf("CreateMapPoint() error = %v", err)
	}
	r.h.roller.queue(4)
	if _, err := r.moveResult(t, r.ana, "Canhão", cannonStartCol+3, cannonStartLine); err != nil {
		t.Fatalf("MoveCombatant(cannon) error = %v", err)
	}
	if got := c.cannonOf(t, c.master); got.GetCol() != cannonStartCol+1 {
		t.Errorf("the cannon stopped in column %d, want %d", got.GetCol(), cannonStartCol+1)
	}
	if n := r.eventCount(t, eventTrapTriggered); n != 1 {
		t.Errorf("trap firings = %d, want one", n)
	}
}

// One long rest ends the concentration, gives back half the hit dice and opens the window to prepare spells, and its
// retry does none of it again.
func TestALongRestEndsAConcentrationGivesHitDiceAndOpensTheWindowOnce(t *testing.T) {
	t.Parallel()
	a := blessedAndOut(t)
	a.adjustVitals(t, a.bri, func(r *playv1.AdjustCharacterVitalsRequest) { r.HitDiceUsed = proto.Int32(2) })
	key := newKey()
	for _, try := range []string{"the rest", "its retry"} {
		res, err := a.master.resource.TakeRest(t.Context(), connect.NewRequest(&playv1.TakeRestRequest{CampaignId: a.campaignID, Kind: playv1.RestKind_REST_KIND_LONG, IdempotencyKey: key}))
		if err != nil {
			t.Fatalf("%s: TakeRest() error = %v", try, err)
		}
		if len(res.Msg.GetVitals()) == 0 {
			t.Errorf("%s answers no vitals", try)
		}
		got := a.vitals(t, a.bri)
		if got.GetHitDiceUsed() != 1 || !got.GetPrepareOpen() {
			t.Errorf("%s: %d hit dice used, window open %v; want 1 and open", try, got.GetHitDiceUsed(), got.GetPrepareOpen())
		}
		a.wantBlessRows(t, try, 0)
	}
}
