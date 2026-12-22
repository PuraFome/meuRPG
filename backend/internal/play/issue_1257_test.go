package play

import (
	"context"
	"errors"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// #1257: a master's call that breaks a rule is refused once with a warning of its own and writes nothing. These tests need
// the database (MEURPG_TEST_DATABASE_URL).

const (
	npcMage = "Mago Sombrio"
	// warningDetail is the type of the detail of the master's warning.
	warningDetail = "meurpg.play.v1.MasterRuleWarning"
)

// wantMasterWarned checks a failed_precondition that carries the detail of the master's warning.
func wantMasterWarned(t *testing.T, call string, err error) {
	t.Helper()
	ce, ok := errors.AsType[*connect.Error](err)
	if !ok || ce.Code() != connect.CodeFailedPrecondition {
		t.Fatalf("%s error = %v, want the master's warning (failed_precondition)", call, err)
	}
	var got []string
	for _, d := range ce.Details() {
		if d.Type() == warningDetail {
			return
		}
		got = append(got, d.Type())
	}
	t.Fatalf("%s is refused with the details %v (%v), want %s", call, got, err, warningDetail)
}

// spentState is what a call could have written for an actor.
type spentState struct {
	events                  int
	action, bonus, reaction bool
	attacks                 int
	slots                   string
}

func (a *armed) spentBy(t *testing.T, label string) spentState {
	t.Helper()
	c := byLabel(t, a.get(t, a.master), label)
	return spentState{
		events: a.events(t), action: c.GetActionUsed(), bonus: c.GetBonusActionUsed(), reaction: c.GetReactionUsed(),
		attacks: a.attacksOf(t, label), slots: a.usedOf(t, label),
	}
}

// wantWarnedUnspent runs the call and wants the warning, with nothing written for the actor.
func (a *armed) wantWarnedUnspent(t *testing.T, actor, call string, run func() error) {
	t.Helper()
	before := a.spentBy(t, actor)
	wantMasterWarned(t, call, run())
	if got := a.spentBy(t, actor); got != before {
		t.Errorf("%s: after the warning %+v, want %+v", call, got, before)
	}
}

// wantWarnedNoEvent is wantWarnedUnspent for a call outside a combat.
func (a *armed) wantWarnedNoEvent(t *testing.T, call string, run func() error) {
	t.Helper()
	before := a.events(t)
	wantMasterWarned(t, call, run())
	if got := a.events(t); got != before {
		t.Errorf("%s: %d events after the warning, want %d", call, got, before)
	}
}

// flatMap is a map of ten rows with the walls and the half cover a test paints.
type flatMap struct {
	mu          sync.Mutex
	cols        int
	walls, half []grid.Square
}

func (o *flatMap) wall(sq ...grid.Square) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.walls = append(o.walls, sq...)
}

func (o *flatMap) Terrain(context.Context, pgx.Tx, string, string) (grid.Terrain, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	g := grid.Grid{Columns: o.cols, Rows: 10}
	t := grid.Terrain{Grid: g, Walls: grid.NewLayer(g), Difficult: grid.NewLayer(g), Cover: grid.NewCoverLayer(g), Surface: grid.NewSurfaceLayer(g)}
	for _, sq := range o.walls {
		t.Walls.Set(sq.Col, sq.Row, true)
	}
	for _, sq := range o.half {
		t.Cover.Set(sq.Col, sq.Row, grid.CoverHalf)
	}
	return t, nil
}

func (o *flatMap) Surface(ctx context.Context, tx pgx.Tx, mapID string, _ grid.Grid) (*grid.SurfaceLayer, error) {
	t, err := o.Terrain(ctx, tx, "", mapID)
	return t.Surface, err
}

// useFlatMap makes a map of cols columns the current one; call it before the combat starts.
func (a *armed) useFlatMap(t *testing.T, cols int) *flatMap {
	t.Helper()
	a.mapID = a.h.newMapOf(a.campaignID, cols, cols*50, 500)
	if _, err := a.master.play.SetCurrentMap(t.Context(), connect.NewRequest(&playv1.SetCurrentMapRequest{CampaignId: a.campaignID, MapId: a.mapID})); err != nil {
		t.Fatalf("SetCurrentMap() error = %v", err)
	}
	o := &flatMap{cols: cols}
	a.h.svc.terrain = o
	return o
}

// wizardNPC creates the NPC wizard of these tests (level 7) and returns its ID.
func (a *armed) wizardNPC(t *testing.T) string {
	t.Helper()
	spells := []string{holdPerson, magicMissileSpell, burningHands, mistyStep, scorchingRay, fireball}
	return a.master.bossCaster(t, a.campaignID, npcMage, 7, []string{fireBolt}, spells, spells)
}

// wizardFight starts a combat with the NPC wizard first and the three heroes, on the squares given (none without a map).
func (a *armed) wizardFight(t *testing.T, theatre bool, at map[string][2]int32) *playv1.Encounter {
	t.Helper()
	return a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.wizardNPC(t)}}, npcRolls: []int{20}, reveal: []string{npcMage},
		players: map[string]int32{"Pensantus": 10, "Toren": 9, "Brisa": 8}, at: at, theatre: theatre,
	})
}

// clericNPC creates an NPC cleric of level 5 with the healing spells and Revivify.
func (a *armed) clericNPC(t *testing.T, name string) *charactersv1.Character {
	t.Helper()
	sheet := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
		BaseScores: &rulesv1.AbilityScores{Strength: 10, Dexterity: 12, Constitution: 12, Intelligence: 10, Wisdom: 16, Charisma: 10},
		RaceKey:    "race:human", Classes: []*charactersv1.ClassLevel{classLevel("class:cleric", 5, "subclass:life")},
		PreparedSpellKeys: []string{cureWounds, healingWord, blessKey, revivify},
	}}}
	res, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_BOSS, Name: name, Sheet: sheet,
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(%s) error = %v", name, err)
	}
	return res.Msg.GetCharacter()
}

// spentWizard is the wizard with its action spent, the fighter out of range and behind a wall.
func spentWizard(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmed(t)
	o := a.useFlatMap(t, 40)
	e := a.wizardFight(t, false, map[string][2]int32{npcMage: {1, 5}, "Toren": {3, 5}, "Pensantus": {3, 7}, "Brisa": {3, 8}})
	a.mustCast(t, a.master, e, npcMage, magicMissileSpell, slotOfLevel(1), []*playv1.SpellTarget{darts(a, t, "Toren", 3)}, noCastRoll)
	a.put(t, "Toren", 31, 5) // 150 ft
	o.wall(grid.Square{Col: 6, Row: 5})
	return a, e
}

func TestIssue1257_AListedCastBreakingSeveralRulesIsWarnedOnce(t *testing.T) {
	t.Parallel()
	a, e := spentWizard(t)
	a.wantWarnedUnspent(t, npcMage, "a second spell, out of range and through a wall", func() error {
		_, err := a.cast(t, a.master, e, npcMage, holdPerson, slotOfLevel(2), a.at(t, "Toren"), noCastRoll)
		return err
	})
}

func TestIssue1257_ASpellAttackLineBreakingSeveralRulesIsWarnedOnce(t *testing.T) {
	t.Parallel()
	a, e := spentWizard(t)
	a.wantWarnedUnspent(t, npcMage, "Fire Bolt after the action, out of range and through a wall", func() error {
		_, err := a.attack(t, a.master, e, npcMage, fireBolt, "Toren", twoD20(15)) // beyond the range: disadvantage
		return err
	})
}
