package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/undotest"
)

// The caster's own move of an area in a combat without a map: the move lists who is in the new area and replaces the
// list. These tests need the database (MEURPG_TEST_DATABASE_URL).

// moveListed moves the only zone of the spell without a map, listing the creatures.
func (c *cave) moveListed(t *testing.T, u *user, spell string, labels []string, edit ...func(*playv1.MoveSpellZoneRequest)) (*playv1.MoveSpellZoneResponse, error) {
	t.Helper()
	ids := make([]string, len(labels))
	for i, l := range labels {
		ids[i] = c.id(t, l)
	}
	return c.moveIDs(t, u, spell, ids, edit...)
}

func (c *cave) moveIDs(t *testing.T, u *user, spell string, ids []string, edit ...func(*playv1.MoveSpellZoneRequest)) (*playv1.MoveSpellZoneResponse, error) {
	t.Helper()
	req := &playv1.MoveSpellZoneRequest{
		CampaignId: c.campaignID, EncounterId: c.get(t, c.master).GetId(), ZoneId: c.oneZone(t, c.master, spell).GetId(),
		CombatantIds: ids, IdempotencyKey: newKey(),
	}
	for _, e := range edit {
		e(req)
	}
	c.h.roller.queue(5, 5, 5, 5, 5, 5)
	res, err := u.combat.MoveSpellZone(t.Context(), connect.NewRequest(req))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func (c *cave) mustMoveListed(t *testing.T, u *user, labels []string, edit ...func(*playv1.MoveSpellZoneRequest)) {
	t.Helper()
	if _, err := c.moveListed(t, u, moonbeamKey, labels, edit...); err != nil {
		t.Fatalf("MoveSpellZone(%v) without a map error = %v", labels, err)
	}
}

// torenBeamNextTurn is moonbeamOfToren on Toren's next turn, with the action free.
func torenBeamNextTurn(t *testing.T, labels ...string) *cave {
	t.Helper()
	c := moonbeamOfToren(t, labels...)
	c.toughen(t, "Ogro")
	c.nextTurnOf(t, "Toren")
	return c
}

func (c *cave) wantTorenMove(t *testing.T, actionUsed bool, labels ...string) {
	t.Helper()
	c.wantMembers(t, c.oneZone(t, c.master, moonbeamKey), labels...)
	if got := byLabel(t, c.get(t, c.master), "Toren").GetActionUsed(); got != actionUsed {
		t.Errorf("Toren's action used = %v, want %v", got, actionUsed)
	}
}

// The move replaces the list, spends the action and asks only who was not a member.
func TestTheCastersMoveWithoutAMapReplacesTheList(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		to    []string
		lines int
	}{
		"a new one joins":             {[]string{"Ogro", "Goblin"}, 1},
		"one takes the other's place": {[]string{"Goblin"}, 1},
		"the same stays":              {[]string{"Ogro"}, 0},
		"nobody":                      {nil, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := torenBeamNextTurn(t, "Ogro")
			lines := c.reasonsCount(t, moonbeamKey, "zone_enter")
			c.mustMoveListed(t, c.caio, tt.to)
			c.wantTorenMove(t, true, tt.to...)
			if got := c.reasonsCount(t, moonbeamKey, "zone_enter") - lines; got != tt.lines {
				t.Errorf("%d zone_enter lines by the move, want %d", got, tt.lines)
			}
		})
	}
}

func TestTheCastersMoveWithoutAMapNeedsTheTurn(t *testing.T) {
	t.Parallel()
	c := moonbeamOfToren(t, "Ogro")
	c.passTo(t, c.get(t, c.master), "Pensantus")
	_, err := c.moveListed(t, c.caio, moonbeamKey, []string{"Goblin"})
	wantBlockedBy(t, "the player off turn", err, blockedNotYourTurn)
	_, err = c.moveListed(t, c.master, moonbeamKey, []string{"Goblin"}, byCaster(ruleActionUsed))
	wantBlockedBy(t, "the master off turn", err, blockedNotYourTurn)
	c.wantMembers(t, c.oneZone(t, c.master, moonbeamKey), "Ogro")
}

// With the action used by the cast, the player is refused and the master is warned and may confirm.
func TestTheCastersMoveWithoutAMapWithTheActionUsed(t *testing.T) {
	t.Parallel()
	c := moonbeamOfToren(t, "Ogro")
	_, err := c.moveListed(t, c.caio, moonbeamKey, []string{"Goblin"})
	wantEncounterBlocked(t, err, usedAction)
	_, err = c.moveListed(t, c.master, moonbeamKey, []string{"Goblin"}, byCaster())
	wantMasterWarned(t, "MoveSpellZone by_caster", err, brk(ruleActionUsed, 0, ""))
	c.wantTorenMove(t, true, "Ogro")
	c.mustMoveListed(t, c.master, []string{"Goblin"}, byCaster(ruleActionUsed))
	c.wantTorenMove(t, true, "Goblin")
}

// A creature the caller does not see is refused as one that does not exist.
func TestTheCastersMoveWithoutAMapListsOnlyWhoTheCallerSees(t *testing.T) {
	t.Parallel()
	c := torenBeamNextTurn(t, "Ogro")
	c.hide(t, "Goblin")
	_, hidden := c.moveListed(t, c.caio, moonbeamKey, []string{"Goblin"})
	wantCode(t, "listing the hidden goblin", hidden, connect.CodeNotFound)
	_, unknown := c.moveIDs(t, c.caio, moonbeamKey, []string{newKey()})
	wantCode(t, "listing nobody's id", unknown, connect.CodeNotFound)
	if hidden.Error() != unknown.Error() {
		t.Errorf("a hidden id is refused with %q, an unknown one with %q", hidden, unknown)
	}
	c.wantTorenMove(t, false, "Ogro")
}

// afterTheMove is what changed for another player and the caster's by a move that lists the ogre, with the hidden goblin
// a member before it or not.
func afterTheMove(t *testing.T, member bool) []string {
	t.Helper()
	listed := []string{"Ogro"}
	if member {
		listed = append(listed, "Goblin")
	}
	c := torenBeamNextTurn(t, listed...)
	c.hide(t, "Goblin")
	w := newUndoWatch(t, c.armed)
	before := c.whatPlayersRead(t, w, moonbeamKey)
	c.mustMoveListed(t, c.caio, []string{"Ogro"})
	c.wantMembers(t, c.oneZone(t, c.master, moonbeamKey), "Ogro")
	return undotest.Difference(before, c.whatPlayersRead(t, w, moonbeamKey))
}

// A hidden member the caster did not list goes out, and nothing tells the players.
func TestTheCastersMoveWithoutAMapDropsAHiddenMemberQuietly(t *testing.T) {
	t.Parallel()
	if d := undotest.Difference(unnumbered(afterTheMove(t, false)), unnumbered(afterTheMove(t, true))); len(d) != 0 {
		t.Errorf("with the hidden goblin a member the move changes another thing for the players:\n%v", d)
	}
}

func TestMoveSpellZoneRefusesAnOriginWithoutAMapAndAListOnOne(t *testing.T) {
	t.Parallel()
	t.Run("an origin without a map", func(t *testing.T) {
		t.Parallel()
		c := torenBeamNextTurn(t, "Ogro")
		_, err := c.moveBeam(t, c.caio, c.oneZone(t, c.master, moonbeamKey).GetId(), 3, 3)
		wantCode(t, "MoveSpellZone(origin) without a map", err, connect.CodeInvalidArgument)
	})
	t.Run("a list on a map", func(t *testing.T) {
		t.Parallel()
		c, z := nextBeam(t)
		_, err := c.moveBeam(t, c.caio, z.GetId(), 14, 7, func(r *playv1.MoveSpellZoneRequest) { r.CombatantIds = []string{c.id(t, "Ogro")} })
		wantCode(t, "MoveSpellZone(combatant_ids) on a map", err, connect.CodeInvalidArgument)
		c.wantBeamAt(t, 18, false)
	})
}

// The undo of a move without a map gives the list, the marks and the action back.
func TestTheUndoOfAMoveWithoutAMapPutsEverythingBack(t *testing.T) {
	t.Parallel()
	for name, to := range map[string][]string{"over an NPC": {"Goblin"}, "over a player": {"Pensantus"}, "over nobody": nil} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := torenBeamNextTurn(t, "Ogro")
			w := newUndoWatch(t, c.armed)
			w.run(t, name, nil, func() { c.mustMoveListed(t, c.caio, to) })
			c.wantTorenMove(t, false, "Ogro")
		})
	}
}
