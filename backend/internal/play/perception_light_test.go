package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Perception checks and the light where the character stands (SRD 5.1, "Vision and Light"): an active check of
// skill:perception on a map with fog takes disadvantage in dim light, and in darkness, unless the master marked it as
// not relying on sight.

const (
	kindOwnLight = playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_PERCEPTION_IN_DIM_LIGHT
	inDimText    = "Você está na penumbra: desvantagem na Percepção"
	inDarkText   = "Você está no escuro: desvantagem na Percepção"
	perceiveKey  = "skill:perception"
)

// lightRig is a trap rig whose fog is connected to play, with a scene open on the cave's map. The map's base light
// is dim and Toren (a human, no darkvision) stands on (8, 7).
type lightRig struct {
	*trapRig
	seen, heard, digs string // the actions: a Perception check, one that does not rely on sight, an Investigation check
}

func newLightRig(t *testing.T) *lightRig {
	t.Helper()
	r := &lightRig{trapRig: newTrapRig(t)}
	r.h.svc.SetFog(r.msvc)
	r.fog(t, mapsv1.LightLevel_LIGHT_LEVEL_DIM)
	r.place(t, r.toren.GetId(), 8, 7)
	x, y := sq(12, 7)
	point, err := r.mc(r.master).CreateMapPoint(t.Context(), connect.NewRequest(&mapsv1.CreateMapPointRequest{
		CampaignId: r.campaignID, MapId: r.mapID, Kind: mapsv1.MapPointKind_MAP_POINT_KIND_SCENE, Name: "Sala", XBp: x, YBp: y,
	}))
	if err != nil {
		t.Fatalf("CreateMapPoint(scene) error = %v", err)
	}
	add := func(key string, notBySight bool) string {
		res, err := r.mc(r.master).AddSceneAction(t.Context(), connect.NewRequest(&mapsv1.AddSceneActionRequest{
			CampaignId: r.campaignID, MapId: r.mapID, PointId: point.Msg.GetPoint().GetId(), Key: key, MaxAttempts: new(int32(0)), NotBySight: notBySight,
		}))
		if err != nil {
			t.Fatalf("AddSceneAction(%s) error = %v", key, err)
		}
		return res.Msg.GetAction().GetId()
	}
	r.seen, r.heard, r.digs = add(perceiveKey, false), add(perceiveKey, true), add("skill:investigation", false)
	if _, err := r.master.play.OpenScene(t.Context(), connect.NewRequest(&playv1.OpenSceneRequest{CampaignId: r.campaignID, PointId: point.Msg.GetPoint().GetId()})); err != nil {
		t.Fatalf("OpenScene() error = %v", err)
	}
	return r
}

// roll rolls a scene action in the app with the roller's next two faces 15 and 4.
func (r *lightRig) roll(t *testing.T, u *user, action string) *playv1.SceneRoll {
	t.Helper()
	r.h.roller.mu.Lock()
	r.h.roller.faces = nil // a face left over from a roll of one die
	r.h.roller.mu.Unlock()
	r.h.roller.queue(15, 4)
	res, err := sceneRollWith(r.armed, u, r.campaignID, action, newKey(), &playv1.RollSceneCheckRequest{Roll: &playv1.RollSceneCheckRequest_RollInApp{RollInApp: true}})
	if err != nil {
		t.Fatalf("RollSceneCheck() error = %v", err)
	}
	return res.GetRoll()
}

// ownLight is the text of the light's source among the sources, "" when there is none.
func ownLight(t *testing.T, sources []*playv1.AdvantageSource) string {
	t.Helper()
	var texts []string
	for _, s := range sources {
		if s.GetKind() == kindOwnLight {
			texts = append(texts, s.GetTextPt())
		}
	}
	if len(texts) > 1 {
		t.Errorf("the light is listed %d times: %v", len(texts), sources)
	}
	return slices.Concat(texts, []string{""})[0]
}

func (r *lightRig) wantRoll(t *testing.T, what string, roll *playv1.SceneRoll, text string) {
	t.Helper()
	face, faces := int32(15), 1
	if text != "" {
		face, faces = 4, 2
	}
	got := roll.GetRoll()
	if n := max(len(got.GetFaces()), 1); n != faces {
		t.Errorf("%s: faces %v, want %d", what, got.GetFaces(), faces)
	}
	if total := face + got.GetModifier(); got.GetTotal() != total {
		t.Errorf("%s: total %d, want %d (the d20 %d)", what, got.GetTotal(), total, face)
	}
	if got := ownLight(t, roll.GetSources()); got != text {
		t.Errorf("%s: the light reads %q, want %q (sources %v)", what, got, text, roll.GetSources())
	}
}

func TestAPerceptionCheckTakesTheLightOfTheRollersSquare(t *testing.T) {
	t.Parallel()
	r := newLightRig(t)
	r.wantRoll(t, "dim", r.roll(t, r.caio, r.seen), inDimText)
	r.wantRoll(t, "dim, marked as not by sight", r.roll(t, r.caio, r.heard), "")
	r.wantRoll(t, "dim, another skill", r.roll(t, r.caio, r.digs), "")
	// Pensantus's darkvision makes dim light count as bright.
	r.place(t, r.pens.GetId(), 5, 8)
	r.wantRoll(t, "dim, darkvision", r.roll(t, r.ana, r.seen), "")

	r.fog(t, mapsv1.LightLevel_LIGHT_LEVEL_DARK)
	r.wantRoll(t, "dark, no darkvision", r.roll(t, r.caio, r.seen), inDarkText)
	r.wantRoll(t, "dark, darkvision", r.roll(t, r.ana, r.seen), inDimText)
	r.wantRoll(t, "dark, marked", r.roll(t, r.caio, r.heard), "")

	r.fog(t, mapsv1.LightLevel_LIGHT_LEVEL_BRIGHT)
	r.wantRoll(t, "bright", r.roll(t, r.caio, r.seen), "")

	r.fog(t, mapsv1.LightLevel_LIGHT_LEVEL_DIM)
	if _, err := r.mc(r.master).SetMapFog(t.Context(), connect.NewRequest(&mapsv1.SetMapFogRequest{CampaignId: r.campaignID, MapId: r.mapID, FogEnabled: new(false)})); err != nil {
		t.Fatalf("SetMapFog(off) error = %v", err)
	}
	r.wantRoll(t, "a map without fog", r.roll(t, r.caio, r.seen), "")
}

func TestAPerceptionCheckWithNoSquareTakesNoLight(t *testing.T) {
	t.Parallel()
	r := newLightRig(t)
	if _, err := r.h.pool.Exec(t.Context(), `DELETE FROM map_tokens WHERE map_id = $1`, r.mapID); err != nil {
		t.Fatalf("take the tokens off: %v", err)
	}
	r.wantRoll(t, "no token", r.roll(t, r.caio, r.seen), "")
}

func TestAPerceptionCheckWithTypedDiceAsksForTheModesDice(t *testing.T) {
	t.Parallel()
	r := newLightRig(t)
	typed := func(action string, faces ...int32) (*playv1.RollSceneCheckResponse, error) {
		return sceneRollWith(r.armed, r.caio, r.campaignID, action, newKey(), &playv1.RollSceneCheckRequest{D20Faces: faces})
	}
	if _, err := typed(r.seen, 15); err == nil {
		t.Errorf("one typed die in dim light was taken, want it refused: the check has disadvantage")
	}
	res, err := typed(r.seen, 15, 4)
	if err != nil || res.GetRoll().GetMode() != playv1.RollMode_ROLL_MODE_DISADVANTAGE || res.GetRoll().GetRoll().GetTotal() != 4+res.GetRoll().GetRoll().GetModifier() {
		t.Errorf("two typed dice = %v, %v; want disadvantage with the 4 counted", res, err)
	}
	if res, err := typed(r.heard, 15); err != nil || res.GetRoll().GetMode() != playv1.RollMode_ROLL_MODE_NORMAL {
		t.Errorf("a marked check with one typed die = %v, %v; want a normal roll", res, err)
	}
}

func TestAGroupCheckOfPerceptionTakesTheLight(t *testing.T) {
	t.Parallel()
	r := newLightRig(t)
	ask := func(t *testing.T, key string, notBySight bool) (*playv1.RequestGroupCheckResponse, error) {
		t.Helper()
		return r.requestGroup(t, r.master, func(q *playv1.RequestGroupCheckRequest) {
			q.SkillKey, q.NotBySight, q.CharacterIds, q.Group = key, notBySight, []string{r.toren.GetId()}, new(false)
		})
	}
	if _, err := ask(t, stealthKey, true); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("a Stealth check marked as not by sight: error = %v, want invalid_argument", err)
	}
	for _, c := range []struct {
		name       string
		notBySight bool
		mode       playv1.RollModeKind
		face       int32
	}{
		{"by sight", false, playv1.RollModeKind_ROLL_MODE_KIND_DISADVANTAGE, 4},
		{"not by sight", true, playv1.RollModeKind_ROLL_MODE_KIND_NORMAL, 15},
	} {
		res, err := ask(t, perceiveKey, c.notBySight)
		if err != nil {
			t.Fatalf("%s: RequestGroupCheck() error = %v", c.name, err)
		}
		id := res.GetGroupCheck().GetId()
		option := r.groupView(t, r.caio).GetYourOption()
		if option.GetMode() != c.mode {
			t.Errorf("%s: the player's option reads %v, want the mode %v", c.name, option, c.mode)
		}
		r.h.roller.mu.Lock()
		r.h.roller.faces = nil
		r.h.roller.mu.Unlock()
		r.h.roller.queue(15, 4)
		rolled, err := r.rollGroupWith(t, r.caio, id, rollIn())
		if err != nil {
			t.Fatalf("%s: RollGroupCheck() error = %v", c.name, err)
		}
		mine := rolled.GetGroupCheck().GetMembers()[0].GetRoll()
		if want := c.face + option.GetModifier(); mine.GetTotal() != want {
			t.Errorf("%s: the roll = %v, want the total %d", c.name, mine, want)
		}
		if listed := slices.ContainsFunc(mine.GetNotes(), func(n *playv1.RollNote) bool { return n.GetLabelPt() == inDimText }); listed == c.notBySight {
			t.Errorf("%s: the notes of the roll are %v", c.name, mine.GetNotes())
		}
		if _, err := r.master.contests.CloseGroupCheck(t.Context(), connect.NewRequest(&playv1.CloseGroupCheckRequest{CampaignId: r.campaignID, IdempotencyKey: newKey(), GroupCheckId: id})); err != nil {
			t.Fatalf("%s: CloseGroupCheck() error = %v", c.name, err)
		}
	}
}

// A puzzle's hint check is a check like the scene's: the light of the roller's square, once.
func TestAHintCheckOfPerceptionTakesTheLight(t *testing.T) {
	t.Parallel()
	r := newLightRig(t)
	r.h.svc.SetPuzzleMaps(r.msvc)
	r.h.svc.puzzles.hints.after = r.h.hints.After
	p := &puzzleTable{armed: r.armed, msvc: r.msvc, server: r.server}
	puz := p.riddle(t, "Enigma", hintCheck(perceiveKey, 30))
	p.show(t, puz.GetId())
	r.h.roller.queue(15, 4)
	res, err := p.tryHintKey(t, r.caio, puz.GetId(), 0, newKey())
	if err != nil {
		t.Fatalf("TryPuzzleHint() error = %v", err)
	}
	if got := res.GetRoll(); got.GetTotal() != 4+got.GetModifier() || res.GetMode() != playv1.RollMode_ROLL_MODE_DISADVANTAGE || ownLight(t, res.GetSources()) != inDimText {
		t.Errorf("the try = %v, want disadvantage from the dim light, the 4 counted", res)
	}
}

// A search for traps reads the light of the squares it searches, and not the roller's own square a second time.
func TestATrapSearchTakesTheLightOnce(t *testing.T) {
	t.Parallel()
	r := newLightRig(t)
	r.fight(t)
	r.h.roller.queue(15, 3)
	res, err := r.caio.play.SearchForTraps(t.Context(), connect.NewRequest(&playv1.SearchForTrapsRequest{
		CampaignId: r.campaignID, IdempotencyKey: newKey(), Skill: perception, Roll: &playv1.SearchForTrapsRequest_RollInApp{RollInApp: true},
	}))
	if err != nil {
		t.Fatalf("SearchForTraps() error = %v", err)
	}
	if got := ownLight(t, res.Msg.GetSources()); got != "" {
		t.Errorf("the search lists the roller's own light too: %v", res.Msg.GetSources())
	}
}

// In a running combat the character stands on its combatant's square, not its token's.
func TestAPerceptionCheckInACombatReadsTheCombatantsSquare(t *testing.T) {
	t.Parallel()
	r := newLightRig(t)
	r.fight(t)
	var col, row int32
	if err := r.h.pool.QueryRow(t.Context(), `SELECT grid_col, grid_row FROM combatants WHERE character_id = $1 AND kind = 'player'`, r.toren.GetId()).Scan(&col, &row); err != nil {
		t.Fatalf("read Toren's square: %v", err)
	}
	if _, err := r.mc(r.master).PaintMapCells(t.Context(), connect.NewRequest(&mapsv1.PaintMapCellsRequest{
		CampaignId: r.campaignID, MapId: r.mapID, Layer: mapsv1.MapLayer_MAP_LAYER_LIGHT, Value: int32(mapsv1.LightLevel_LIGHT_LEVEL_BRIGHT),
		Squares: []*mapsv1.MapSquare{{Col: col, Row: row}},
	})); err != nil {
		t.Fatalf("PaintMapCells() error = %v", err)
	}
	r.wantRoll(t, "a bright square in the combat", r.roll(t, r.caio, r.seen), "")
	if _, err := r.h.pool.Exec(t.Context(), `UPDATE combatants SET grid_col = grid_col + 1 WHERE character_id = $1`, r.toren.GetId()); err != nil {
		t.Fatalf("move Toren: %v", err)
	}
	r.wantRoll(t, "a dim square in the combat", r.roll(t, r.caio, r.seen), inDimText)
}

// The light of a character's square, and the mark, are told to nobody but that player and the master.
func TestAnotherPlayerLearnsNothingOfTheRollersLight(t *testing.T) {
	t.Parallel()
	r := newLightRig(t)
	r.wantRoll(t, "the roller", r.roll(t, r.caio, r.seen), inDimText)
	ask := r.mustRequestGroup(t, func(q *playv1.RequestGroupCheckRequest) { q.SkillKey = perceiveKey })
	r.mustRollGroup(t, r.caio, ask.GetId(), 9)
	scene, err := r.ana.play.GetOpenScene(t.Context(), connect.NewRequest(&playv1.GetOpenSceneRequest{CampaignId: r.campaignID}))
	if err != nil {
		t.Fatalf("GetOpenScene() error = %v", err)
	}
	for who, read := range map[string]string{
		"the scene":       jsonOf(scene.Msg),
		"the group check": jsonOf(r.groupView(t, r.ana)),
		"the map":         jsonOf(r.getMap(t, r.ana)),
	} {
		for _, word := range []string{"penumbra", "no escuro", "PERCEPTION_IN_DIM_LIGHT", "notBySight"} {
			if strings.Contains(read, word) {
				t.Errorf("Pensantus's player reads %q in %s: %s", word, who, read)
			}
		}
	}
}
