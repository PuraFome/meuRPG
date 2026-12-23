package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The live move and the log line of a creature of 2 x 2 squares reach who sees any square of it, and nobody else (RN-10).
func TestRN10_SpaceAnOgresMoveAndLineReachWhoSeesAFarSquare(t *testing.T) {
	t.Parallel()
	f := newFogCave(t)
	f.spaceFight(t)
	f.groupVision(t, false)
	f.aim(t, map[string][2]int32{
		"Goblin 1": {20, 2}, "Goblin 2": {21, 2}, "Goblin 3": {22, 2},
		"Brisa": {17, 3}, "Pensantus": {18, 3}, "Escudeiro": {19, 3}, "Toren": {12, 7},
	})
	col := f.firstColumnAtTheEdgeOfSight(t)
	players := map[string]*user{"caio": f.caio, "ana": f.ana, "bia": f.bia}
	s := f.watchAll(t)
	f.mustMove(t, f.master, "Ogro", col, 7) // outside its turn: a placement, live but no line of the log
	sees := map[string]bool{}
	for name, u := range players {
		for _, sq := range [][2]int{{0, 7}, {1, 7}, {0, 8}, {1, 8}} {
			sees[name] = sees[name] || f.seesSquare(t, u, int(col)+sq[0], sq[1])
		}
	}
	if !sees["caio"] || (sees["ana"] && sees["bia"]) {
		t.Fatalf("the fixture: sees = %v, want Toren's player and not every player", sees)
	}
	const marker = 15
	f.markEnd(t, marker)
	ogre := f.id(t, "Ogro")
	for name, w := range map[string]*watcher{"master": s.master, "caio": s.caio, "ana": s.ana, "bia": s.bia} {
		heard := slices.ContainsFunc(f.collect(t, w, marker), movedOf(ogre))
		if want := name == "master" || sees[name]; heard != want {
			t.Errorf("%s hears the ogre's move: %v, want %v", name, heard, want)
		}
	}
	f.wantOgreActionLine(t, players, sees)
}

// wantOgreActionLine checks the line of an act of the ogre, on its own turn: it goes by the same squares as the move.
func (f *fogCave) wantOgreActionLine(t *testing.T, players map[string]*user, sees map[string]bool) {
	t.Helper()
	e := f.passTo(t, f.get(t, f.master), "Ogro")
	lines := map[string]int{}
	for name, u := range players {
		lines[name] = strings.Count(f.logOf(t, u), "Ogro")
	}
	if _, err := f.takeActionRaw(t, f.master, e, "Ogro", "standard:dodge", nil); err != nil {
		t.Fatalf("TakeAction(standard:dodge) error = %v", err)
	}
	for name, u := range players {
		if got := strings.Count(f.logOf(t, u), "Ogro") > lines[name]; got != sees[name] {
			t.Errorf("%s reads the line of the ogre's action: %v, want %v", name, got, sees[name])
		}
	}
}

func movedOf(id string) func(*playv1.WatchGameSessionResponse) bool {
	return func(ev *playv1.WatchGameSessionResponse) bool { return ev.GetCombatantMoved().GetCombatantId() == id }
}

// The maps module is told the space of a rider as its mount's, unless the mount is hidden.
func TestRN10_SpaceCombatPositionsOfARider(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.fight(t)
	c.steed(t)
	c.sitOn(t, "Toren", "Ogro")
	toren := byLabel(t, c.get(t, c.master), "Toren").GetCharacterId()
	for _, tc := range []struct {
		hidden bool
		side   int
	}{{false, 2}, {true, 0}} {
		c.execSQL(t, `UPDATE combatants SET hidden = $1 WHERE id = $2`, tc.hidden, c.id(t, "Ogro"))
		pos, err := c.h.svc.CombatPositions(t.Context(), nil, c.campaignID, c.mapID)
		if err != nil {
			t.Fatalf("CombatPositions() error = %v", err)
		}
		if got := pos.Spaces[toren].Side; got != tc.side {
			t.Errorf("mount hidden %v: Toren's space has side %d, want %d", tc.hidden, got, tc.side)
		}
	}
}

// A character that leaves the combat while its familiar's sight is changing has the change filed as one outside a combat.
func TestMR036_SpaceFamiliarSightOfACharacterThatLeftIsFiledOutsideTheCombat(t *testing.T) {
	t.Parallel()
	s := newShapers(t)
	s.nanquim(t)
	e := s.pensantusFirst(t, map[string][2]int32{"Pensantus": {4, 4}, "Nanquim": {6, 4}})
	s.mustSight(t, s.ana, s.pens, true)
	if _, err := s.endTurn(t, s.master, e, true); err != nil {
		t.Fatalf("EndTurn() error = %v", err)
	}
	s.h.svc.afterSightRead = func(string) {
		s.h.svc.afterSightRead = nil
		if _, err := s.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
			CampaignId: s.campaignID, EncounterId: e.GetId(), CombatantId: s.id(t, "Pensantus"), IdempotencyKey: newKey(),
		})); err != nil {
			t.Errorf("RemoveCombatant() error = %v", err)
		}
	}
	t.Cleanup(func() { s.h.svc.afterSightRead = nil })
	s.mustSight(t, s.ana, s.pens, false)
	var combat *string
	if err := s.h.pool.QueryRow(t.Context(), `SELECT encounter_id::text FROM session_events WHERE kind = $1 ORDER BY seq DESC LIMIT 1`, eventFamiliarSight).Scan(&combat); err != nil {
		t.Fatalf("read the event: %v", err)
	}
	if combat != nil {
		t.Errorf("the stop is filed under the combat %s", *combat)
	}
}
