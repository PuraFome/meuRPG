package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Without a map, the attack a warlock gives up to its familiar is an attack of a turn (RN-25): it takes a distance, puts
// the two together or parts them, and reads the same in the options, the roll, the request for a mode and a held roll.
// These tests need the database (MEURPG_TEST_DATABASE_URL).

// shooterFamiliar is a chain table without a map whose familiar is the sprite, with the key of its shortbow.
func shooterFamiliar(t *testing.T) (*chainTable, string) {
	t.Helper()
	return shooterOf(t, loneWarlock())
}

func shooterOf(t *testing.T, s chainSetup) (*chainTable, string) {
	t.Helper()
	s.theatre, s.monster = true, "monster:sprite"
	c := newChainTable(t, s)
	for _, a := range c.mustOptions(t, c.bia, c.e, "Fagulha").GetOptions().GetAttacks() {
		if !a.GetAttack().GetMelee() {
			return c, a.GetAttack().GetKey()
		}
	}
	t.Fatal("the sprite has no ranged attack")
	return nil, ""
}

// shoot is the familiar's shortbow on the goblin from the distance, rolled in the app.
func (c *chainTable) shoot(t *testing.T, key string, d playv1.AttackDistance) (*playv1.RollAttackResponse, error) {
	t.Helper()
	return c.attackAs(t, c.bia, c.e, "Fagulha", key, "Goblin", far(d, inAppRoll), true)
}

// offered is what the familiar's options say of the goblin with the attack: the distances, and the entry of each.
func (c *chainTable) offered(t *testing.T, key string) ([]*playv1.AttackDistanceOption, *playv1.TargetInReach) {
	t.Helper()
	list := distanceList(c.mustOptions(t, c.bia, c.e, "Fagulha"), key)
	for _, tg := range list.GetTargets() {
		if tg.GetCombatantId() == c.id(t, "Goblin") {
			return list.GetDistances(), tg
		}
	}
	t.Fatalf("the options of %s list no goblin: %v", key, list)
	return nil, nil
}

func TestBeside_TheFamiliarShootsFromEachDistanceItsOptionsList(t *testing.T) {
	t.Parallel()
	for _, d := range []playv1.AttackDistance{farInReach, farLong, farBeyond} {
		t.Run(distanceName(d), func(t *testing.T) {
			t.Parallel()
			c, key := shooterFamiliar(t)
			choices, goblin := c.offered(t, key)
			if !slices.ContainsFunc(choices, func(o *playv1.AttackDistanceOption) bool { return o.GetDistance() == d }) || len(choices) != 3 {
				t.Fatalf("distances = %v, want in reach, long and beyond", optionsText(choices))
			}
			if d == farBeyond {
				_, err := c.shoot(t, key, d)
				wantBlockedBy(t, "a shot from beyond", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_TARGET_OUT_OF_REACH)
				return
			}
			c.h.roller.queue(12, 9)
			res, err := c.shoot(t, key, d)
			if err != nil {
				t.Fatalf("RollAttack() error = %v", err)
			}
			want := rolledNormal
			if d == farLong {
				want = rolledDisadvantage
			}
			if at := atDistance(goblin, d); at.GetRollMode() != want || res.GetRoll().GetMode() != want {
				t.Errorf("mode offered %v, rolled %v; want %v", at.GetRollMode(), res.GetRoll().GetMode(), want)
			}
			c.wantBeside(t, "after a shot", map[string][]string{"Fagulha": {}})
		})
	}
}

func TestBeside_TheFamiliarsBitePutsThePairOnAndTheUndoTakesItOff(t *testing.T) {
	t.Parallel()
	s := loneWarlock()
	s.theatre = true
	c := newChainTable(t, s)
	c.mustFamiliar(t, 1)
	c.wantBeside(t, "after the bite", map[string][]string{"Fagulha": {"Goblin"}, "Goblin": {"Fagulha"}})
	c.mustUndo(t, c.e)
	c.wantBeside(t, "after the undo", map[string][]string{"Fagulha": {}, "Goblin": {}})
	c.wantSpent(t, "after the undo", spent{})
}

func TestBeside_TheMasterPartsTheFamiliarsPair(t *testing.T) {
	t.Parallel()
	for _, d := range []playv1.AttackDistance{farInReach, farLong} {
		t.Run(distanceName(d), func(t *testing.T) {
			t.Parallel()
			c, key := shooterFamiliar(t)
			c.mustBeside(t, c.e, "Goblin", "Fagulha")
			c.h.roller.queue(12, 9)
			if _, err := c.attackAs(t, c.master, c.e, "Fagulha", key, "Goblin", far(d, inAppRoll), true); err != nil {
				t.Fatalf("RollAttack() by the master error = %v", err)
			}
			c.wantBeside(t, "after the master's distance", map[string][]string{"Fagulha": {}, "Goblin": {}})
		})
	}
}

func TestBeside_TheFamiliarAsksForAModeFromADistanceAndRollsFromIt(t *testing.T) {
	t.Parallel()
	c, key := shooterFamiliar(t)
	asked, err := c.bia.combat.RequestRollMode(t.Context(), connect.NewRequest(&playv1.RequestRollModeRequest{
		CampaignId: c.campaignID, EncounterId: c.e.GetId(), AttackerId: c.id(t, "Fagulha"), AttackKey: key, TargetId: c.id(t, "Goblin"),
		RollMode: rolledNormal, Reason: "o vento parou", IdempotencyKey: newKey(), Distance: farLong,
	}))
	if err != nil {
		t.Fatalf("RequestRollMode() error = %v", err)
	}
	id := asked.Msg.GetRequest().GetId()
	if err := c.answerMode(t, c.master, c.e, id, rolledNormal); err != nil {
		t.Fatalf("AnswerRollModeRequest() error = %v", err)
	}
	c.h.roller.queue(12, 9)
	res, err := c.attackAs(t, c.bia, c.e, "Fagulha", key, "Goblin", far(farLong, func(r *playv1.RollAttackRequest) {
		inAppRoll(r)
		r.RollModeRequestId = id
	}), true)
	if err != nil {
		t.Fatalf("RollAttack() from the distance of the request error = %v", err)
	}
	if got := res.GetRoll().GetMode(); got != rolledNormal {
		t.Errorf("mode = %v, want the one the master gave", got)
	}
}

// heldFamiliar passes the Cutting Words window the familiar's roll waits on: the roll is made again from the request the
// server kept.
func (c *chainTable) heldFamiliar(t *testing.T) {
	t.Helper()
	w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS)
	if w == nil {
		t.Fatalf("the roll does not wait: %v", c.windows(t, c.master))
	}
	c.h.roller.queue(12, 9)
	c.mustAnswer(t, c.master, c.e, w.GetId(), passAnswer)
}

func TestBeside_AHeldRollOfTheFamiliarKeepsItsDistance(t *testing.T) {
	t.Parallel()
	s := loneWarlock()
	s.bard = true
	c, key := shooterOf(t, s)
	c.h.roller.queue(12, 9)
	req := &playv1.RollAttackRequest{
		CampaignId: c.campaignID, EncounterId: c.e.GetId(), AttackerId: c.id(t, "Fagulha"), AttackKey: key, TargetId: c.id(t, "Goblin"),
		IdempotencyKey: newKey(), AsReaction: true, Distance: farLong,
	}
	inAppRoll(req)
	if _, err := c.bia.combat.RollAttack(t.Context(), connect.NewRequest(req)); err != nil {
		t.Fatalf("RollAttack() error = %v", err)
	}
	c.heldFamiliar(t)
	res, err := c.bia.combat.RollAttack(t.Context(), connect.NewRequest(req))
	if err != nil {
		t.Fatalf("RollAttack() again error = %v", err)
	}
	if got := res.Msg.GetRoll().GetMode(); got != rolledDisadvantage {
		t.Errorf("mode = %v, want the long range of the distance it was held with", got)
	}
	line := c.lineOf(t, c.master)
	if got := line.GetAttackGivenUpBy(); got != "Brisa" {
		t.Errorf("attack given up by %q, want the warlock", got)
	}
	c.wantBeside(t, "after the replay", map[string][]string{"Fagulha": {}})
	c.wantSpent(t, "after the replay", spent{action: true, attacks: 1, reaction: true, logged: 1})
}

func TestBeside_AHeldBiteOfTheFamiliarStillMarks(t *testing.T) {
	t.Parallel()
	s := loneWarlock()
	s.theatre, s.bard = true, true
	c := newChainTable(t, s)
	c.mustFamiliar(t, 1)
	c.heldFamiliar(t)
	c.wantBeside(t, "after the replay", map[string][]string{"Fagulha": {"Goblin"}})
}

func TestBeside_AReactionByHandTakesNoDistanceAndMarksNobody(t *testing.T) {
	t.Parallel()
	a, e := distanceFight(t)
	a.nothingDone(t, "Toren", func() {
		_, err := a.attackAs(t, a.master, e, "Goblin", sword, "Pensantus", far(farBeside, inAppRoll), true)
		wantCode(t, "a reaction by hand with a distance", err, connect.CodeInvalidArgument)
	})
	a.h.roller.queue(2)
	if _, err := a.attackAs(t, a.master, e, "Goblin", sword, "Pensantus", inAppRoll, true); err != nil {
		t.Fatalf("a reaction by hand error = %v", err)
	}
	a.wantBeside(t, "after the reaction", map[string][]string{"Goblin": {}, "Pensantus": {}})
}
