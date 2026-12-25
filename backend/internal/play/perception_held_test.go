package play

import (
	"slices"
	"testing"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A d20 that waits for Lucky keeps the mode and the reasons it was asked with, whatever the light becomes before the
// answer: the scene's check, the group check and the puzzle's hint.

// heldLight is one direction of the change: the light the d20 is asked in, the light at the answer, and what the
// roll keeps.
type heldLight struct {
	name          string
	asked, answer mapsv1.LightLevel
	faces         []int // the faces the roller gives: a 1 among them asks Lucky
	mode          playv1.RollMode
	light         string
}

var heldLights = []heldLight{
	{"the light goes on", mapsv1.LightLevel_LIGHT_LEVEL_DIM, mapsv1.LightLevel_LIGHT_LEVEL_BRIGHT, []int{15, 1}, playv1.RollMode_ROLL_MODE_DISADVANTAGE, inDimText},
	{"the light goes out", mapsv1.LightLevel_LIGHT_LEVEL_BRIGHT, mapsv1.LightLevel_LIGHT_LEVEL_DIM, []int{1}, playv1.RollMode_ROLL_MODE_NORMAL, ""},
}

// newHeldLightRig is the light rig with Brisa, the halfling, on a square of the cave's map.
func newHeldLightRig(t *testing.T, h heldLight) *lightRig {
	t.Helper()
	r := newLightRig(t)
	r.place(t, r.bri.GetId(), 9, 7)
	r.fog(t, h.asked)
	r.h.roller.mu.Lock()
	r.h.roller.faces = nil
	r.h.roller.mu.Unlock()
	r.h.roller.queue(h.faces...)
	return r
}

// keep answers the Lucky question with the 1 kept, after the light changed.
func (r *lightRig) keep(t *testing.T, h heldLight, offer *playv1.HeldRollOffer) *playv1.AnswerHeldRollResponse {
	t.Helper()
	if offer.GetLucky() == nil {
		t.Fatalf("%s: the offer = %v, want the Lucky question", h.name, offer)
	}
	r.fog(t, h.answer)
	res, err := r.answerHeldRollKey(t, r.bia, offer.GetHoldId(), newKey(), func(q *playv1.AnswerHeldRollRequest) {
		q.Answer = &playv1.AnswerHeldRollRequest_Lucky{Lucky: &playv1.LuckyAnswer{}}
	})
	if err != nil {
		t.Fatalf("%s: AnswerHeldRoll() error = %v", h.name, err)
	}
	return res
}

func TestAHeldSceneCheckKeepsTheLightItWasAskedIn(t *testing.T) {
	t.Parallel()
	for _, h := range heldLights {
		r := newHeldLightRig(t, h)
		key := newKey()
		roll := func() (*playv1.RollSceneCheckResponse, error) {
			return sceneRollWith(r.armed, r.bia, r.campaignID, r.seen, key, &playv1.RollSceneCheckRequest{Roll: &playv1.RollSceneCheckRequest_RollInApp{RollInApp: true}})
		}
		asked, err := roll()
		if err != nil {
			t.Fatalf("%s: RollSceneCheck() error = %v", h.name, err)
		}
		got := r.keep(t, h, asked.GetHeldRollOffer()).GetSceneCheck().GetRoll()
		if again, err := roll(); err != nil || again.GetRoll().GetId() != got.GetId() {
			t.Errorf("%s: the retry of the key = %v, %v; want the roll made", h.name, again, err)
		}
		if n := max(len(got.GetRoll().GetFaces()), 1); got.GetMode() != h.mode || n != len(h.faces) || ownLight(t, got.GetSources()) != h.light {
			t.Errorf("%s: the roll = %v, want mode %v, %d dice and the light %q", h.name, got, h.mode, len(h.faces), h.light)
		}
	}
}

func TestAHeldGroupCheckKeepsTheLightItWasAskedIn(t *testing.T) {
	t.Parallel()
	for _, h := range heldLights {
		r := newHeldLightRig(t, h)
		ask := r.mustRequestGroup(t, func(q *playv1.RequestGroupCheckRequest) {
			q.SkillKey, q.CharacterIds, q.Group = perceiveKey, []string{r.bri.GetId()}, new(false)
		})
		res, err := r.rollGroupWith(t, r.bia, ask.GetId(), rollIn())
		if err != nil {
			t.Fatalf("%s: RollGroupCheck() error = %v", h.name, err)
		}
		r.keep(t, h, res.GetHeldRollOffer())
		mine := r.groupView(t, r.bia).GetMembers()[0].GetRoll()
		listed := slices.ContainsFunc(mine.GetNotes(), func(n *playv1.RollNote) bool { return n.GetLabelPt() == inDimText })
		if n := max(len(mine.GetFaces()), 1); n != len(h.faces) || listed != (h.light != "") {
			t.Errorf("%s: the roll = %v, want %d dice and the light %q", h.name, mine, len(h.faces), h.light)
		}
	}
}

func TestAHeldHintCheckKeepsTheLightItWasAskedIn(t *testing.T) {
	t.Parallel()
	for _, h := range heldLights {
		r := newHeldLightRig(t, h)
		r.h.svc.SetPuzzleMaps(r.msvc)
		r.h.svc.puzzles.hints.after = r.h.hints.After
		p := &puzzleTable{armed: r.armed, msvc: r.msvc, server: r.server}
		puz := p.riddle(t, "Enigma", hintCheck(perceiveKey, 30))
		p.show(t, puz.GetId())
		key := newKey()
		asked, err := p.tryHintKey(t, r.bia, puz.GetId(), 0, key)
		if err != nil {
			t.Fatalf("%s: TryPuzzleHint() error = %v", h.name, err)
		}
		done := r.keep(t, h, asked.GetHeldRollOffer()).GetHintTry()
		if n := max(len(done.GetRoll().GetFaces()), 1); done.GetMode() != h.mode || n != len(h.faces) || ownLight(t, done.GetSources()) != h.light {
			t.Errorf("%s: the try = %v, want mode %v, %d dice and the light %q", h.name, done, h.mode, len(h.faces), h.light)
		}
	}
}
