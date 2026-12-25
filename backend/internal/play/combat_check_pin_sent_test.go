package play

import (
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// check_pin is the server's to write: what a caller sends in it changes nothing, with a question open or without, and a
// retry of the key is taken and answered the same whatever it sends there. A forged pin of advantage with no circumstance of the
// light stands against a Perception check in dim light, which has disadvantage.

func forgedPin() *playv1.CheckPin {
	return &playv1.CheckPin{Sources: []*playv1.CheckPinSource{{Kind: "help", Effect: 1}}}
}

// wantInDim checks a check's dice and mode: two dice and disadvantage from the light, whatever was sent.
func wantInDim(t *testing.T, what string, dice int, mode, want bool) {
	t.Helper()
	if dice != 2 || !mode || !want {
		t.Errorf("%s: %d dice, disadvantage %v, the light listed %v; want 2, true, true", what, dice, mode, want)
	}
}

func wantSame(t *testing.T, what string, first, again proto.Message) {
	t.Helper()
	if !proto.Equal(first, again) {
		t.Errorf("%s: the retry answered %v, want %v", what, again, first)
	}
}

// pinned is one way a check is asked: send rolls it as u with the pin and the key.
type pinned struct {
	name string
	send func(t *testing.T, r *lightRig, u *user, characterID, key string, pin *playv1.CheckPin) proto.Message
}

func pinnedRoads() []pinned {
	return []pinned{
		{"the scene check", func(t *testing.T, r *lightRig, u *user, _, key string, pin *playv1.CheckPin) proto.Message {
			t.Helper()
			res, err := sceneRollWith(r.armed, u, r.campaignID, r.seen, key, &playv1.RollSceneCheckRequest{
				Roll: &playv1.RollSceneCheckRequest_RollInApp{RollInApp: true}, CheckPin: pin,
			})
			if err != nil {
				t.Fatalf("RollSceneCheck() error = %v", err)
			}
			return res
		}},
		{"the player's group check", func(t *testing.T, r *lightRig, u *user, id, key string, pin *playv1.CheckPin) proto.Message {
			t.Helper()
			check := r.askedOnce(t, id)
			res, err := u.contests.RollGroupCheck(t.Context(), connect.NewRequest(&playv1.RollGroupCheckRequest{
				CampaignId: r.campaignID, IdempotencyKey: key, GroupCheckId: check, Roll: rollIn(), CheckPin: pin,
			}))
			if err != nil {
				t.Fatalf("RollGroupCheck() error = %v", err)
			}
			return res.Msg
		}},
		{"the master's roll for the player", func(t *testing.T, r *lightRig, _ *user, id, key string, pin *playv1.CheckPin) proto.Message {
			t.Helper()
			check := r.askedOnce(t, id)
			res, err := r.master.contests.RollForPlayer(t.Context(), connect.NewRequest(&playv1.RollForPlayerRequest{
				CampaignId: r.campaignID, IdempotencyKey: key, GroupCheckId: check, CharacterId: id, Roll: rollIn(), CheckPin: pin,
			}))
			if err != nil {
				t.Fatalf("RollForPlayer() error = %v", err)
			}
			return res.Msg
		}},
	}
}

// askedOnce is the open Perception check of the character, asked at the first call.
func (r *lightRig) askedOnce(t *testing.T, characterID string) string {
	t.Helper()
	if open := r.groupView(t, r.master); open.GetId() != "" {
		return open.GetId()
	}
	return r.askPerception(t, characterID)
}

func TestACheckPinSentByACallerChangesNothing(t *testing.T) {
	t.Parallel()
	for _, road := range pinnedRoads() {
		t.Run(road.name, func(t *testing.T) {
			t.Parallel()
			r := newLightRig(t)
			r.h.roller.mu.Lock()
			r.h.roller.faces = nil
			r.h.roller.mu.Unlock()
			r.h.roller.queue(15, 4)
			key := newKey()
			first := road.send(t, r, r.caio, r.toren.GetId(), key, forgedPin())
			again := road.send(t, r, r.caio, r.toren.GetId(), key, nil)
			wantSame(t, road.name, again, road.send(t, r, r.caio, r.toren.GetId(), key, forgedPin()))
			if scene, ok := first.(*playv1.RollSceneCheckResponse); ok {
				roll := scene.GetRoll()
				wantInDim(t, road.name, 2, roll.GetMode() == playv1.RollMode_ROLL_MODE_DISADVANTAGE, ownLight(t, roll.GetSources()) == inDimText)
				return
			}
			roll := memberOf(r.groupView(t, r.master), r.toren.GetId()).GetRoll()
			listed := len(roll.GetNotes()) == 1 && roll.GetNotes()[0].GetLabelPt() == inDimText
			wantInDim(t, road.name, len(roll.GetFaces()), roll.GetMode() == playv1.RollModeKind_ROLL_MODE_KIND_DISADVANTAGE, listed)
		})
	}
}

// With a question open (Brisa rolls a 1 and Lucky asks) the pin kept is the server's, and the retry of the key, with
// another pin or none, gives the same question.
func TestACheckPinSentByACallerDoesNotChangeAKeptCheck(t *testing.T) {
	t.Parallel()
	for _, road := range pinnedRoads() {
		t.Run(road.name, func(t *testing.T) {
			t.Parallel()
			r := newHeldLightRig(t, heldLight{asked: heldLights[0].asked, faces: []int{15, 1}})
			u := r.bia
			if road.name == "the master's roll for the player" {
				u = r.master
			}
			key := newKey()
			first := road.send(t, r, u, r.bri.GetId(), key, forgedPin())
			wantSame(t, road.name, first, road.send(t, r, u, r.bri.GetId(), key, &playv1.CheckPin{}))
			offers := r.listHeldRolls(t, r.bia)
			if len(offers) != 1 {
				t.Fatalf("questions = %v, want one", offers)
			}
			res, err := r.answerHeldRollKey(t, r.bia, offers[0].GetHoldId(), newKey(), func(q *playv1.AnswerHeldRollRequest) {
				q.Answer = &playv1.AnswerHeldRollRequest_Lucky{Lucky: &playv1.LuckyAnswer{}}
			})
			if err != nil {
				t.Fatalf("AnswerHeldRoll() error = %v", err)
			}
			if road.name == "the scene check" {
				roll := res.GetSceneCheck().GetRoll()
				wantInDim(t, road.name, 2, roll.GetMode() == playv1.RollMode_ROLL_MODE_DISADVANTAGE, ownLight(t, roll.GetSources()) == inDimText)
				return
			}
			roll := memberOf(r.groupView(t, r.master), r.bri.GetId()).GetRoll()
			listed := len(roll.GetNotes()) == 1 && roll.GetNotes()[0].GetLabelPt() == inDimText
			wantInDim(t, road.name, len(roll.GetFaces()), roll.GetMode() == playv1.RollModeKind_ROLL_MODE_KIND_DISADVANTAGE, listed)
		})
	}
}

func TestACheckPinSentWithAHintChangesNothing(t *testing.T) {
	t.Parallel()
	for _, h := range heldLights {
		for _, faces := range [][]int{{15, 4}, {15, 1}} {
			r := newLightRig(t)
			r.place(t, r.bri.GetId(), 9, 7)
			r.fog(t, h.asked)
			r.h.roller.mu.Lock()
			r.h.roller.faces = nil
			r.h.roller.mu.Unlock()
			r.h.roller.queue(faces...)
			r.h.svc.SetPuzzleMaps(r.msvc)
			r.h.svc.puzzles.hints.after = r.h.hints.After
			p := &puzzleTable{armed: r.armed, msvc: r.msvc, server: r.server}
			puz := p.riddle(t, "Enigma", hintCheck(perceiveKey, 30))
			p.show(t, puz.GetId())
			req := &playv1.TryPuzzleHintRequest{
				CampaignId: r.campaignID, PuzzleId: puz.GetId(), IdempotencyKey: newKey(), CheckPin: forgedPin(),
				Roll: &playv1.TryPuzzleHintRequest_RollInApp{RollInApp: true},
			}
			send := func() *playv1.TryPuzzleHintResponse {
				res, err := p.pc(r.bia).TryPuzzleHint(t.Context(), connect.NewRequest(req))
				if err != nil {
					t.Fatalf("%s: TryPuzzleHint() error = %v", h.name, err)
				}
				return res.Msg
			}
			first := send()
			req.CheckPin = nil
			again := send()
			req.CheckPin = forgedPin()
			wantSame(t, h.name, again, send())
			dim := h.asked == heldLights[0].asked
			offered := first.GetHeldRollOffer()
			if offered == nil && ((first.GetMode() == playv1.RollMode_ROLL_MODE_DISADVANTAGE) != dim || (ownLight(t, first.GetSources()) == inDimText) != dim) {
				t.Errorf("%s: the try = %v, want the light's circumstances alone", h.name, first)
			}
		}
	}
}
