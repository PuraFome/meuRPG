package leaktest

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1/mapsv1connect"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/uid"
)

// A walk outside a combat stops at a trap the character does not know (MR-035, RN-10): before it fires, nothing a player is answered
// says it is there; after it, the other player and the table screen read what any trap that fired on a landing tells.

// walkTurn ends the combat, puts Toren back on (10, 13), next to the unrevealed trap-caio at (11, 13), and lets the players move.
func walkTurn(w *world) {
	w.t.Helper()
	must(w.master.combat.EndEncounter(w.t.Context(), rq(&playv1.EndEncounterRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), IdempotencyKey: newKey()})))
	w.place(w.fogMap, w.toren.GetId(), 10, 13)
	setPlayersMove(w, true)
}

func setPlayersMove(w *world, on bool) {
	w.t.Helper()
	must(w.master.maps.SetMapPlayersMove(w.t.Context(), rq(&mapsv1.SetMapPlayersMoveRequest{CampaignId: w.campaign, MapId: w.fogMap, Enabled: on})))
}

func (w *world) walk(characterID string, col, row int) reply {
	x, y := at(col, row)
	return w.caio.call(mapsv1connect.MapServiceMoveMapTokensProcedure, &mapsv1.MoveMapTokensRequest{CampaignId: w.campaign, MapId: w.fogMap, CharacterIds: []string{characterID}, XBp: x, YBp: y})
}

// movedAnswer is a move's answer without the time it was written.
func movedAnswer(t *testing.T, r reply) *mapsv1.MoveMapTokensResponse {
	t.Helper()
	if !r.ok() {
		t.Fatalf("the move: status %d %s", r.status, r.body)
	}
	out := &mapsv1.MoveMapTokensResponse{}
	if err := protojson.Unmarshal(r.body, out); err != nil {
		t.Fatalf("read the move's answer: %v", err)
	}
	for _, mv := range out.GetMoves() {
		mv.GetToken().UpdatedAt = nil
	}
	return out
}

// TestAWalkThatDoesNotReachAHiddenTrapAnswersAsWithoutIt: the same move, and the same refused moves, before and after the master hides
// a trap beside the way of the move and on the way of the move the master closed.
func TestAWalkThatDoesNotReachAHiddenTrapAnswersAsWithoutIt(t *testing.T) {
	w := newWorld(t)
	walkTurn(w)
	type answered struct {
		moved            *mapsv1.MoveMapTokensResponse
		notYours, closed reply
	}
	ask := func() answered {
		t.Helper()
		var a answered
		a.moved = movedAnswer(t, w.walk(w.toren.GetId(), 8, 13))
		w.place(w.fogMap, w.toren.GetId(), 10, 13)
		a.notYours = w.walk(w.pens.GetId(), 8, 13)
		setPlayersMove(w, false)
		a.closed = w.walk(w.toren.GetId(), 6, 11) // the line from (10, 13) goes through (8, 12)
		setPlayersMove(w, true)
		return a
	}
	without := ask()
	w.point(w.fogMap, mapsv1.MapPointKind_MAP_POINT_KIND_TRAP, w.secrets.marker("trap-beside-name"), w.secrets.marker("trap-beside-description"), 8, 12, func(r *mapsv1.CreateMapPointRequest) {
		r.Trap = w.trapSpec()
	})
	with := ask()
	if !proto.Equal(without.moved, with.moved) {
		t.Errorf("the move's answer changed with a hidden trap beside the way: %v and %v", without.moved, with.moved)
	}
	for name, pair := range map[string][2]reply{"someone else's token": {without.notYours, with.notYours}, "a move the master closed": {without.closed, with.closed}} {
		if pair[0].ok() || pair[0].status != pair[1].status || !bytes.Equal(pair[0].body, pair[1].body) {
			t.Errorf("%s: %d %s and %d %s, want the same refusal", name, pair[0].status, pair[0].body, pair[1].status, pair[1].body)
		}
	}
}

// TestAWalkStoppedByATrapTellsTheOthersWhatALandingDoes: Caio's walk stops on trap-caio and fires it; his next one ends on another trap,
// which fires as a landing does. Ana's stream carries the same news both times, field by field, once what names the two walks apart is
// taken out. (The table screen's stream says only "read again", with no field to compare.)
func TestAWalkStoppedByATrapTellsTheOthersWhatALandingDoes(t *testing.T) {
	w := newWorld(t)
	walkTurn(w)
	ana := w.watchStream(w.ana)
	heard := func(col, row int) (*mapsv1.MoveMapTokensResponse, []string) {
		t.Helper()
		w.settle(ana)
		n := ana.count()
		res := movedAnswer(t, w.walk(w.toren.GetId(), col, row))
		w.settle(ana)
		return res, eventsAfter(ana, n)
	}
	stopped, afterStop := heard(12, 13)
	if mv := stopped.GetMoves()[0]; mv.GetStoppedBy() != mapsv1.MapMoveStop_MAP_MOVE_STOP_TRAP || mv.GetSquaresMoved() != 1 {
		t.Fatalf("the walk = %v, want it stopped by the trap after one square", stopped)
	}
	next := w.point(w.fogMap, mapsv1.MapPointKind_MAP_POINT_KIND_TRAP, w.secrets.marker("trap-next-name"), w.secrets.marker("trap-next-description"), 11, 12, func(r *mapsv1.CreateMapPointRequest) {
		r.Trap = w.trapSpec()
	})
	landed, afterLanding := heard(11, 12)
	if mv := landed.GetMoves()[0]; mv.GetStoppedBy() != mapsv1.MapMoveStop_MAP_MOVE_STOP_UNSPECIFIED {
		t.Fatalf("the walk onto the trap = %v, want it got there", landed)
	}
	names := []string{w.pts["trap-caio"].GetName(), next.GetName()}
	stopNews, landingNews := bareNews(t, afterStop, names), bareNews(t, afterLanding, names)
	if len(stopNews) == 0 || !slices.Equal(stopNews, landingNews) {
		t.Errorf("Ana heard %v after the stop and %v after the landing, want the same", stopNews, landingNews)
	}
}

// bareNews are the different events of a stream, without their ids, times, squares, numbers in the session and the names given.
func bareNews(t *testing.T, events, names []string) []string {
	t.Helper()
	out := make([]string, 0, len(events))
	for _, ev := range events {
		var v any
		if err := json.Unmarshal([]byte(ev), &v); err != nil {
			t.Fatalf("read an event: %v", err)
		}
		body, err := json.Marshal(bare(v, names)) // the keys come out sorted
		if err != nil {
			t.Fatalf("write an event: %v", err)
		}
		out = append(out, string(body))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// bare empties, all the way down, what differs between two walks of the same kind; the fields stay, so one more or one less still shows.
func bare(v any, names []string) any {
	switch x := v.(type) {
	case map[string]any:
		for k, f := range x {
			switch k {
			case "sessionSeq", "xBp", "yBp", "col", "row":
				x[k] = nil
			default:
				x[k] = bare(f, names)
			}
		}
	case []any:
		for i, f := range x {
			x[i] = bare(f, names)
		}
	case string:
		_, isID := uid.Canonical(x)
		_, notTime := time.Parse(time.RFC3339Nano, x)
		if isID || notTime == nil || slices.Contains(names, x) {
			return ""
		}
	}
	return v
}
