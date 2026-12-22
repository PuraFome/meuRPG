package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A question that is dropped, whatever drops it, is told to the master and to whoever reads it, once: their lists of held rolls read
// again. A player who is neither hears nothing of it.

// heldToldTimes is how many times who heard HeldRollsChanged.
func heldToldTimes(heard []*playv1.WatchGameSessionResponse) int {
	n := 0
	for _, ev := range heard {
		if ev.GetHeldRollsChanged() != nil {
			n++
		}
	}
	return n
}

// dropHints listens as the master and every player of the table.
func dropHints(t *testing.T, a *armed) *hintRig {
	t.Helper()
	return newHintRig(t, a.h, a.campaignID, a.master, map[string]*user{"Caio": a.caio, "Ana": a.ana, "Bia": a.bia})
}

// wantDropTold says the master and the roller heard HeldRollsChanged once, and the other players not at all.
func wantDropTold(t *testing.T, g *hintRig, roller string) {
	t.Helper()
	for who, heard := range g.drain() {
		want := 0
		if who == "master" || who == roller {
			want = 1
		}
		if got := heldToldTimes(heard); got != want {
			t.Errorf("%s heard HeldRollsChanged %d times, want %d", who, got, want)
		}
	}
}

func TestAWindowClosedWithoutTheRollTellsTheQuestionWasDropped(t *testing.T) {
	t.Parallel()
	rollers := map[string]string{"concentration_save": "Ana", "effect_save": "Caio"}
	for _, c := range otherAnswers {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := c.hold(t, true, false)
			w := h.f.windowOf(t, h.f.master, c.window)
			if w == nil {
				t.Fatal("the save's window is not open")
			}
			g := dropHints(t, h.f.armed)
			c.answer(t, h, w.GetId())
			wantDropTold(t, g, rollers[c.held])
		})
	}
}

func TestARemovedMoverTellsTheQuestionWasDropped(t *testing.T) {
	t.Parallel()
	table := newOfferStrikeTable(t, "")
	party := favorPartyOf(t, table.armed)
	if err := party.grant(table.toren.GetId()); err != nil {
		t.Fatalf("GrantFavor() error = %v", err)
	}
	table.h.roller.queue(1, 1)
	table.spendOnTheOffer(t, party, "Goblin")
	goblin := table.id(t, "Goblin")
	g := dropHints(t, table.armed)
	if _, err := table.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
		CampaignId: table.campaignID, EncounterId: table.e.GetId(), CombatantId: goblin, IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveCombatant(Goblin) error = %v", err)
	}
	wantDropTold(t, g, "Caio")
}

func TestACombatThatStartsTellsTheQuestionWasDropped(t *testing.T) {
	t.Parallel()
	r := halflingSearch(t)
	askLuckyInASearch(t, r, false)
	g := dropHints(t, r.armed)
	r.start(t, plan{npcs: []*playv1.Participant{{CharacterId: r.capitao.GetId()}}, npcRolls: []int{2}, setup: true})
	wantDropTold(t, g, "Caio")
}

// DismissCreature takes the creature out of the combat in the characters module's transaction.
func TestACreatureSentAwayTellsItsQuestionWasDropped(t *testing.T) {
	t.Parallel()
	a, e := wolfFight(t)
	a.giveCombatantDie(t, "Lobo atroz 1", e)
	a.h.roller.queue(2)
	res, err := a.attack(t, a.bia, e, "Lobo atroz 1", direWolfBite, "Goblin", inAppRoll)
	if err != nil || res.GetHeldRollOffer().GetHoldId() == "" {
		t.Fatalf("the wolf's attack = %v, %v; want the die's question", res, err)
	}
	var creature string
	if err := a.h.pool.QueryRow(t.Context(), `SELECT creature_id::text FROM combatants WHERE id = $1`, a.id(t, "Lobo atroz 1")).Scan(&creature); err != nil {
		t.Fatalf("read the wolf's creature: %v", err)
	}
	g := dropHints(t, a)
	if err := a.dismissCall(t, a.master, creature)(); err != nil {
		t.Fatalf("DismissCreature() error = %v", err)
	}
	wantDropTold(t, g, "Bia")
}

// A rest is game time passing: a Bardic die that runs out with it takes the question of the check that waits for it.
func TestARestThatRunsOutADieTellsItsQuestionWasDropped(t *testing.T) {
	t.Parallel()
	a := newResourceTable(t)
	dalila, dalilaID := joinDalila(t, a.h, a.master, a.campaignID)
	point, actions := a.h.newScene(a.mapID, "O muro do pátio", true, 3, sceneSpec{key: "skill:athletics", dc: new(int32(25))})
	a.openScene(t, point)
	if _, err := a.giveOutside(t, a.bia, dalilaID); err != nil {
		t.Fatalf("GiveBardicInspirationOutside() error = %v", err)
	}
	res, err := dalila.play.RollSceneCheck(t.Context(), connect.NewRequest(&playv1.RollSceneCheckRequest{
		CampaignId: a.campaignID, ActionId: actions[0], IdempotencyKey: newKey(), Roll: &playv1.RollSceneCheckRequest_RollInApp{RollInApp: true},
	}))
	if err != nil || res.Msg.GetHeldRollOffer().GetHoldId() == "" {
		t.Fatalf("RollSceneCheck() = %v, %v; want the die's question", res, err)
	}
	g := newHintRig(t, a.h, a.campaignID, a.master, map[string]*user{"Dalila": dalila, "Ana": a.ana})
	a.rest(t, playv1.RestKind_REST_KIND_SHORT)
	wantDropTold(t, g, "Dalila")
	if got := a.listHeldRolls(t, a.master); len(got) != 0 {
		t.Errorf("the master still lists the held questions %v", got)
	}
}
