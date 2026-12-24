package play

import (
	"testing"

	"connectrpc.com/connect"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A move outside a combat that walks into a trap's area (MR-035): it stops on the first square and the trap fires.

// walkStart puts the characters' tokens on row 7, one row each from there, on column 6.
func (r *trapRig) walkStart(t *testing.T, ids ...string) {
	t.Helper()
	for i, id := range ids {
		r.place(t, id, 6, 7+i)
	}
}

// walk moves the tokens on a map as u, the first to the square.
func (r *trapRig) walk(t *testing.T, u *user, mapID string, col, row int, ids ...string) *mapsv1.MoveMapTokensResponse {
	t.Helper()
	x, y := sq(col, row)
	res, err := r.mc(u).MoveMapTokens(t.Context(), connect.NewRequest(&mapsv1.MoveMapTokensRequest{
		CampaignId: r.campaignID, MapId: mapID, CharacterIds: ids, XBp: x, YBp: y,
	}))
	if err != nil {
		t.Fatalf("MoveMapTokens(%d, %d) error = %v", col, row, err)
	}
	return res.Msg
}

// playersMove lets the players move their own tokens on the cave's map.
func (r *trapRig) playersMove(t *testing.T) {
	t.Helper()
	if _, err := r.mc(r.master).SetMapPlayersMove(t.Context(), connect.NewRequest(&mapsv1.SetMapPlayersMoveRequest{CampaignId: r.campaignID, MapId: r.mapID, Enabled: true})); err != nil {
		t.Fatalf("SetMapPlayersMove() error = %v", err)
	}
}

// wantWalked checks where a move's token i ended, how far it got and why it stopped.
func wantWalked(t *testing.T, res *mapsv1.MoveMapTokensResponse, i, col, row, moved int, stop mapsv1.MapMoveStop) {
	t.Helper()
	mv := res.GetMoves()[i]
	x, y := sq(col, row)
	if mv.GetToken().GetXBp() != x || mv.GetToken().GetYBp() != y || int(mv.GetSquaresMoved()) != moved || mv.GetStoppedBy() != stop {
		t.Errorf("token %d = at (%d, %d) bp after %d squares, stopped by %v; want square (%d, %d), %d squares, %v",
			i, mv.GetToken().GetXBp(), mv.GetToken().GetYBp(), mv.GetSquaresMoved(), mv.GetStoppedBy(), col, row, moved, stop)
	}
}

func (r *trapRig) wantState(t *testing.T, p *mapsv1.MapPoint, want mapsv1.TrapState) {
	t.Helper()
	if got := r.point(t, r.master, p.GetId()).GetTrap().GetState(); got != want {
		t.Errorf("the trap %s = %v, want %v", p.GetName(), got, want)
	}
}

const (
	walkArmed     = mapsv1.TrapState_TRAP_STATE_ARMED
	walkTriggered = mapsv1.TrapState_TRAP_STATE_TRIGGERED
	walkThere     = mapsv1.MapMoveStop_MAP_MOVE_STOP_UNSPECIFIED
	walkTrap      = mapsv1.MapMoveStop_MAP_MOVE_STOP_TRAP
)

// TestMR035_AWalkOutsideACombatStopsAtTheTrap: the master's drag and a player's own move across a trap nobody knows end on its first
// square, the trap fires and the damage waits.
func TestMR035_AWalkOutsideACombatStopsAtTheTrap(t *testing.T) {
	t.Parallel()
	for name, asPlayer := range map[string]bool{"the master's drag": false, "a player's own move": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newTrapRig(t)
			hole := r.trap(t, "Fosso Dourado", 8, 7, pit("1d6"))
			r.playersMove(t)
			r.walkStart(t, r.toren.GetId())
			who := r.master
			if asPlayer {
				who = r.caio
			}
			r.h.roller.queue(5)
			res := r.walk(t, who, r.mapID, 9, 7, r.toren.GetId())
			wantWalked(t, res, 0, 8, 7, 2, walkTrap)
			if got := res.GetMoves()[0].GetSquaresAsked(); got != 3 {
				t.Errorf("squares asked = %d, want 3", got)
			}
			r.wantState(t, hole, walkTriggered)
			if d := r.trapDamages(t); len(d) != 1 || d[0].GetCharacterName() != "Toren" || d[0].GetAmount() != 5 {
				t.Errorf("trap damages = %v, want 5 on Toren", d)
			}
		})
	}
}

// TestMR035_AWalkThatEndsOnTheFirstSquareWasNotStopped: the trap fires and the answer says the token got there.
func TestMR035_AWalkThatEndsOnTheFirstSquareWasNotStopped(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	hole := r.trap(t, "Fosso Dourado", 8, 7)
	r.walkStart(t, r.toren.GetId())
	wantWalked(t, r.walk(t, r.master, r.mapID, 8, 7, r.toren.GetId()), 0, 8, 7, 2, walkThere)
	r.wantState(t, hole, walkTriggered)
}

// TestMR035_AGroupWalkStopsOnlyWhoEntersTheTrapFirst: one stop per trap, for the fewest squares then the order asked; the rest arrive.
// An NPC in the group neither stops nor fires.
func TestMR035_AGroupWalkStopsOnlyWhoEntersTheTrapFirst(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	hole := r.trap(t, "Fosso Dourado", 8, 8)
	line := r.trap(t, "Linha", 8, 9)
	r.walkStart(t, r.goblins.GetId(), r.pens.GetId(), r.toren.GetId())
	res := r.walk(t, r.master, r.mapID, 10, 7, r.goblins.GetId(), r.pens.GetId(), r.toren.GetId())
	wantWalked(t, res, 0, 10, 7, 4, walkThere)
	wantWalked(t, res, 1, 8, 8, 2, walkTrap)
	wantWalked(t, res, 2, 8, 9, 2, walkTrap)
	r.wantState(t, hole, walkTriggered)
	r.wantState(t, line, walkTriggered)
}

// TestMR035_AnNPCWalksOverATrap: an NPC's token that crosses a trap nobody knows is not stopped and fires nothing.
func TestMR035_AnNPCWalksOverATrap(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	hole := r.trap(t, "Fosso Dourado", 8, 7)
	r.walkStart(t, r.goblins.GetId())
	wantWalked(t, r.walk(t, r.master, r.mapID, 10, 7, r.goblins.GetId()), 0, 10, 7, 4, walkThere)
	r.wantState(t, hole, walkArmed)
}

// TestMR035_AnNPCWalksAheadOfACharacterOverATrap: in a group, the NPC whose line enters the area first walks over it, and the character
// behind it is the one stopped, who fires it.
func TestMR035_AnNPCWalksAheadOfACharacterOverATrap(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	hole := r.trap(t, "Fosso Dourado", 8, 7)
	r.place(t, r.goblins.GetId(), 7, 7)
	r.place(t, r.toren.GetId(), 6, 7)
	res := r.walk(t, r.master, r.mapID, 11, 7, r.goblins.GetId(), r.toren.GetId())
	wantWalked(t, res, 0, 11, 7, 4, walkThere)
	wantWalked(t, res, 1, 8, 7, 2, walkTrap)
	r.wantState(t, hole, walkTriggered)
}

// TestMR035_AByHandTrapIsWalkedOver: a trap the master fires by hand stops no walk.
func TestMR035_AByHandTrapIsWalkedOver(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	hole := r.trap(t, "Fosso Dourado", 8, 7, manualTrap)
	r.walkStart(t, r.toren.GetId())
	wantWalked(t, r.walk(t, r.master, r.mapID, 10, 7, r.toren.GetId()), 0, 10, 7, 4, walkThere)
	r.wantState(t, hole, walkArmed)
}

// TestMR035_ADiagonalWalkStopsAtTheTrap: the squares walked to the stop are counted as the squares asked are, by range.
func TestMR035_ADiagonalWalkStopsAtTheTrap(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	hole := r.trap(t, "Fosso Dourado", 7, 8)
	r.walkStart(t, r.toren.GetId())
	res := r.walk(t, r.master, r.mapID, 8, 8, r.toren.GetId())
	wantWalked(t, res, 0, 7, 8, 1, walkTrap)
	if got := res.GetMoves()[0].GetSquaresAsked(); got != 2 {
		t.Errorf("squares asked = %d, want 2", got)
	}
	r.wantState(t, hole, walkTriggered)
}

// TestMR035_AHiddenTokenIsStoppedByATrap: a character's token the master hid walks into a trap as any other.
func TestMR035_AHiddenTokenIsStoppedByATrap(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	hole := r.trap(t, "Fosso Dourado", 8, 7)
	r.walkStart(t, r.toren.GetId())
	if _, err := r.mc(r.master).SetMapTokenHidden(t.Context(), connect.NewRequest(&mapsv1.SetMapTokenHiddenRequest{CampaignId: r.campaignID, MapId: r.mapID, CharacterId: r.toren.GetId(), Hidden: true})); err != nil {
		t.Fatalf("SetMapTokenHidden() error = %v", err)
	}
	wantWalked(t, r.walk(t, r.master, r.mapID, 10, 7, r.toren.GetId()), 0, 8, 7, 2, walkTrap)
	r.wantState(t, hole, walkTriggered)
}

// TestMR035_AGroupDoesNotNoticeATrapOneOfItsTokensFires: the one who arrives beside a trap that another token of the same move fires
// is not also told it noticed it.
func TestMR035_AGroupDoesNotNoticeATrapOneOfItsTokensFires(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	r.walkStart(t, r.toren.GetId(), r.pens.GetId())
	// Made after the tokens stand there: placing them would already notice it.
	hole := r.trap(t, "Fosso Dourado", 8, 7, func(s *mapsv1.TrapSpec) { s.NoticeDc = 1 })
	res := r.walk(t, r.master, r.mapID, 9, 7, r.toren.GetId(), r.pens.GetId())
	wantWalked(t, res, 0, 8, 7, 2, walkTrap)
	wantWalked(t, res, 1, 9, 8, 3, walkThere)
	r.wantState(t, hole, walkTriggered)
	if n := r.eventCount(t, "trap_noticed"); n != 0 {
		t.Errorf("trap_noticed events = %d, want 0: the trap that fired was not also noticed", n)
	}
}

// TestMR035_AKnownTrapIsWalkedOver: a trap the character knows stops nothing, and fires for who ends inside its area.
func TestMR035_AKnownTrapIsWalkedOver(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	hole := r.trap(t, "Fosso Dourado", 8, 7)
	if _, err := r.mc(r.master).RevealTrap(t.Context(), connect.NewRequest(&mapsv1.RevealTrapRequest{CampaignId: r.campaignID, MapId: r.mapID, PointId: hole.GetId(), CharacterIds: []string{r.toren.GetId()}})); err != nil {
		t.Fatalf("RevealTrap() error = %v", err)
	}
	r.walkStart(t, r.toren.GetId())
	wantWalked(t, r.walk(t, r.master, r.mapID, 10, 7, r.toren.GetId()), 0, 10, 7, 4, walkThere)
	r.wantState(t, hole, walkArmed)
	wantWalked(t, r.walk(t, r.master, r.mapID, 8, 7, r.toren.GetId()), 0, 8, 7, 2, walkThere)
	r.wantState(t, hole, walkTriggered)
}

// TestMR035_AWalkStopsOnlyWhereALandingWouldFire: with no session, a combat without a map or a disarmed trap, a move goes all the way.
func TestMR035_AWalkStopsOnlyWhereALandingWouldFire(t *testing.T) {
	t.Parallel()
	cases := map[string]func(t *testing.T, r *trapRig, hole *mapsv1.MapPoint){
		"no open session": func(t *testing.T, r *trapRig, _ *mapsv1.MapPoint) {
			t.Helper()
			open, err := r.h.svc.queries.GetOpenGameSession(t.Context(), r.campaignID)
			if err != nil {
				t.Fatalf("GetOpenGameSession() error = %v", err)
			}
			if _, err := r.master.play.EndGameSession(t.Context(), connect.NewRequest(&playv1.EndGameSessionRequest{CampaignId: r.campaignID, GameSessionId: open.ID})); err != nil {
				t.Fatalf("EndGameSession() error = %v", err)
			}
		},
		"a combat without a map": func(t *testing.T, r *trapRig, _ *mapsv1.MapPoint) {
			t.Helper()
			r.start(t, plan{theatre: true, npcs: []*playv1.Participant{{CharacterId: r.goblins.GetId()}}, npcRolls: []int{2}, players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1}})
		},
		"a disarmed trap": func(t *testing.T, r *trapRig, hole *mapsv1.MapPoint) {
			t.Helper()
			if _, err := r.mc(r.master).DisarmTrap(t.Context(), connect.NewRequest(&mapsv1.DisarmTrapRequest{CampaignId: r.campaignID, MapId: r.mapID, PointId: hole.GetId()})); err != nil {
				t.Fatalf("DisarmTrap() error = %v", err)
			}
		},
	}
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newTrapRig(t)
			hole := r.trap(t, "Fosso Dourado", 8, 7)
			r.walkStart(t, r.toren.GetId())
			set(t, r, hole)
			wantWalked(t, r.walk(t, r.master, r.mapID, 10, 7, r.toren.GetId()), 0, 10, 7, 4, walkThere)
			if got := r.point(t, r.master, hole.GetId()).GetTrap().GetState(); got == walkTriggered {
				t.Errorf("the trap fired")
			}
		})
	}
}

// TestMR035_AWalkOnAMapThePlayersDoNotSeeIsNotStopped: nothing fires on a map the master is still preparing.
func TestMR035_AWalkOnAMapThePlayersDoNotSeeIsNotStopped(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	other := r.secondMap(t)
	hole := r.trapOn(t, other, "Fosso Dourado", 8, 7)
	r.placeOn(t, other, r.toren.GetId(), 6, 7)
	wantWalked(t, r.walk(t, r.master, other, 10, 7, r.toren.GetId()), 0, 10, 7, 4, walkThere)
	if got := r.stateOf(t, other, hole.GetId()); got != walkArmed {
		t.Errorf("the trap = %v, want armed", got)
	}
}

// TestMR035_AWalkStopsWhileACombatRunsOnAnotherMap: the combat takes only its own map's moves.
func TestMR035_AWalkStopsWhileACombatRunsOnAnotherMap(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	r.fight(t)
	other := r.secondMap(t)
	if _, err := r.mc(r.master).SetMapRevealed(t.Context(), connect.NewRequest(&mapsv1.SetMapRevealedRequest{CampaignId: r.campaignID, MapId: other, Revealed: true})); err != nil {
		t.Fatalf("SetMapRevealed() error = %v", err)
	}
	hole := r.trapOn(t, other, "Fosso Dourado", 8, 7)
	r.placeOn(t, other, r.toren.GetId(), 6, 7)
	wantWalked(t, r.walk(t, r.master, other, 10, 7, r.toren.GetId()), 0, 8, 7, 2, walkTrap)
	if got := r.stateOf(t, other, hole.GetId()); got != walkTriggered {
		t.Errorf("the trap = %v, want triggered", got)
	}
}

// TestMR035_ADoorPastTheTrapStaysShut: the walk opens the doors it walked through, not the ones past where it stopped.
func TestMR035_ADoorPastTheTrapStaysShut(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	r.trap(t, "Fosso Dourado", 8, 7)
	r.walkStart(t, r.toren.GetId())
	if _, err := r.mc(r.master).PaintMapCells(t.Context(), connect.NewRequest(&mapsv1.PaintMapCellsRequest{
		CampaignId: r.campaignID, MapId: r.mapID, Layer: mapsv1.MapLayer_MAP_LAYER_DOORS, Value: int32(mapsv1.DoorState_DOOR_STATE_CLOSED), Squares: []*mapsv1.MapSquare{{Col: 9, Row: 7}},
	})); err != nil {
		t.Fatalf("PaintMapCells(door) error = %v", err)
	}
	wantWalked(t, r.walk(t, r.master, r.mapID, 10, 7, r.toren.GetId()), 0, 8, 7, 2, walkTrap)
	terrain, err := r.msvc.Terrain(t.Context(), nil, r.campaignID, r.mapID)
	if err != nil {
		t.Fatalf("Terrain() error = %v", err)
	}
	if got := terrain.Doors.Get(9, 7); int32(got) != int32(mapsv1.DoorState_DOOR_STATE_CLOSED) {
		t.Errorf("the door past the trap = %v, want still closed", got)
	}
}

// TestMR035_AWalkWhoseTrapDidNotFireSaysNoTrap: disarmed between the move and the firing, the stop has no reason to give.
func TestMR035_AWalkWhoseTrapDidNotFireSaysNoTrap(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	hole := r.trap(t, "Fosso Dourado", 8, 7)
	r.walkStart(t, r.toren.GetId())
	r.h.svc.afterTrapRead = func() {
		if _, err := r.mc(r.master).DisarmTrap(t.Context(), connect.NewRequest(&mapsv1.DisarmTrapRequest{CampaignId: r.campaignID, MapId: r.mapID, PointId: hole.GetId()})); err != nil {
			t.Errorf("DisarmTrap() error = %v", err)
		}
	}
	wantWalked(t, r.walk(t, r.master, r.mapID, 10, 7, r.toren.GetId()), 0, 8, 7, 2, mapsv1.MapMoveStop_MAP_MOVE_STOP_BLOCKED)
}
