package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A spell of one cube at a distance is placed on a point within range and takes everybody inside, as a sphere does (RN-23).
// These tests need the database (MEURPG_TEST_DATABASE_URL). The cave: Toren, a druid (Faerie Fire, a 20-foot cube within
// 60 feet, Fire Storm and Control Water), and Pensantus, a wizard (Hypnotic Pattern and Slow).

const (
	faerieFireKey = "spell:faerie-fire"
	fireStormKey  = "spell:fire-storm"
	waterKey      = "spell:control-water"
)

func cubeCave(t *testing.T) *cave {
	t.Helper()
	return newCaveOf(t, 9, []string{hypnoticPatternKey, slowSpell}, func(a *armed) *charactersv1.Character {
		return a.caio.caster(t, a.campaignID, "Toren", "class:druid", "race:human", 13, abilities(10, 12, 14, 16, 10),
			nil, nil, nil, []string{faerieFireKey, fireStormKey, waterKey})
	})
}

// cubeFight puts Pensantus between the two goblins of the pair, with Toren on turn west of them.
func (c *cave) cubeFight(t *testing.T, theatre bool) *playv1.Encounter {
	t.Helper()
	p := plan{
		npcs:     []*playv1.Participant{{CharacterId: c.goblins.GetId(), Count: 2}},
		npcRolls: []int{2, 2},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		reveal:   []string{"Goblin 1", "Goblin 2"},
		theatre:  theatre,
	}
	if !theatre {
		p.at = map[string][2]int32{"Toren": {6, 12}, "Pensantus": {11, 12}, "Brisa": {3, 7}, "Goblin 1": {10, 12}, "Goblin 2": {12, 12}}
	}
	return c.start(t, p)
}

func TestFaerieFireAtAPointTakesWhoIsInsideTheFriendInTheMiddleToo(t *testing.T) {
	t.Parallel()
	c := cubeCave(t)
	e := c.cubeFight(t, false)
	wantPlacements(t, c.mustOptions(t, c.caio, e, "Toren"), map[string]wantPlacement{
		faerieFireKey: {playv1.AreaPlacement_AREA_PLACEMENT_POINT, 20, 60},
	})
	want := []string{"Goblin 1", "Goblin 2", "Pensantus"}
	res, err := c.preview(t, c.caio, "Toren", faerieFireKey, slotOfLevel(1), at(11, 12), nil)
	if err != nil {
		t.Fatalf("PreviewSpellArea() error = %v", err)
	}
	if got := labelsOfTargets(res); !slices.Equal(got, want) || !previewTarget2(t, res, "Pensantus").GetAlly() {
		t.Fatalf("the cube holds %v, want %v with the friend marked", got, want)
	}
	c.h.roller.queue(1, 1, 1)
	c.mustCastArea(t, c.caio, "Toren", faerieFireKey, slotOfLevel(1), at(11, 12), nil)
	if got := sortedKeys(c.castTargetsOf(t, e)); !slices.Equal(got, want) {
		t.Errorf("the log's targets = %v, want %v", got, want)
	}
}

func TestNoCubeOfTwentyFeetTakesTwoCreaturesFurtherApartThanItsSide(t *testing.T) {
	t.Parallel()
	c := cubeCave(t)
	c.cubeFight(t, false)
	c.mustMove(t, c.master, "Goblin 1", 8, 12)
	c.mustMove(t, c.master, "Pensantus", 9, 14)
	c.mustMove(t, c.master, "Goblin 2", 12, 12) // four squares apart: the side is four, so a side of five would take both
	alone := map[string]bool{}
	for col := int32(5); col <= 14; col++ {
		for row := int32(10); row <= 14; row++ {
			res, err := c.preview(t, c.master, "Toren", faerieFireKey, slotOfLevel(1), at(col, row), nil)
			if err != nil {
				t.Fatalf("PreviewSpellArea(%d,%d) error = %v", col, row, err)
			}
			got := labelsOfTargets(res)
			one, two := slices.Contains(got, "Goblin 1"), slices.Contains(got, "Goblin 2")
			if one && two {
				t.Fatalf("the cube at (%d,%d) takes both goblins: %v", col, row, got)
			}
			alone["Goblin 1"], alone["Goblin 2"] = alone["Goblin 1"] || one, alone["Goblin 2"] || two
		}
	}
	if !alone["Goblin 1"] || !alone["Goblin 2"] {
		t.Errorf("the points tried never take each goblin (%v), so they prove nothing", alone)
	}
}

func TestAPlayersCubeBeyondTheRangeIsRefusedAndTheMastersIsNot(t *testing.T) {
	t.Parallel()
	c := cubeCave(t)
	c.cubeFight(t, false)
	c.mustMove(t, c.master, "Toren", 1, 7) // 60 feet are 12 squares
	if _, err := c.preview(t, c.caio, "Toren", faerieFireKey, slotOfLevel(1), at(13, 7), nil); err != nil {
		t.Fatalf("PreviewSpellArea() at the range error = %v", err)
	}
	if _, err := c.castArea(t, c.caio, "Toren", faerieFireKey, slotOfLevel(1), at(16, 7), nil); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("CastSpell() beyond the range error = %v, want failed_precondition", err)
	}
	if _, err := c.preview(t, c.master, "Toren", faerieFireKey, slotOfLevel(1), at(16, 7), nil); err != nil {
		t.Errorf("PreviewSpellArea() as the master beyond the range error = %v", err)
	}
}

func TestWithoutAMapACubeTakesTheList(t *testing.T) {
	t.Parallel()
	c := cubeCave(t)
	e := c.cubeFight(t, true)
	wantPlacements(t, c.mustOptions(t, c.caio, e, "Toren"), map[string]wantPlacement{faerieFireKey: {}})
	if _, err := c.castAt(t, c.caio, "Toren", faerieFireKey, 1, at(11, 12)); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("CastSpell() with a point and no map error = %v, want invalid_argument", err)
	}
	c.h.roller.queue(1, 1)
	res, err := c.castAt(t, c.caio, "Toren", faerieFireKey, 1, nil, "Goblin 1", "Goblin 2")
	if err != nil || len(res.GetCast().GetTargets()) != 2 {
		t.Errorf("CastSpell() with the list = %v, %v; want the two listed", res.GetCast().GetTargets(), err)
	}
}

func TestSeveralCubesAChoiceOfSixAndAWhirlpoolKeepTheListOnAMap(t *testing.T) {
	t.Parallel()
	c := cubeCave(t)
	e := c.cubeFight(t, false)
	wantPlacements(t, c.mustOptions(t, c.caio, e, "Toren"), map[string]wantPlacement{fireStormKey: {}, waterKey: {}})
	wantPlacements(t, c.mustOptions(t, c.ana, c.passTo(t, e, "Pensantus"), "Pensantus"), map[string]wantPlacement{
		slowSpell:          {},
		hypnoticPatternKey: {playv1.AreaPlacement_AREA_PLACEMENT_POINT, 30, 120},
	})
	c.passTo(t, c.get(t, c.master), "Toren")
	if _, err := c.castAt(t, c.caio, "Toren", fireStormKey, 7, at(11, 12)); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("CastSpell(Fire Storm) with a point error = %v, want invalid_argument", err)
	}
	c.h.roller.queue(5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5)
	res, err := c.castAt(t, c.caio, "Toren", fireStormKey, 7, nil, "Goblin 2")
	if err != nil || len(res.GetCast().GetTargets()) != 1 {
		t.Errorf("CastSpell(Fire Storm) with a list = %v, %v; want the one listed", res.GetCast().GetTargets(), err)
	}
}

func TestTheMasterPlacesAnNPCsCubeOnAPoint(t *testing.T) {
	t.Parallel()
	a, e := monsterFight(t, "monster:drow", "Drow")
	e = a.passTo(t, e, "Drow")
	var source string
	for _, s := range a.mustOptions(t, a.master, e, "Drow").GetOptions().GetSpells() {
		if s.GetSpell().GetKey() == faerieFireKey && s.GetGrant() != nil {
			source = s.GetGrant().GetSourceKey()
		}
	}
	if source == "" {
		t.Fatal("the Drow's options list no granted Faerie Fire")
	}
	res, err := a.master.combat.CastSpell(t.Context(), connect.NewRequest(&playv1.CastSpellRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CasterId: a.id(t, "Drow"), SpellKey: faerieFireKey, GrantedBy: source, IdempotencyKey: newKey(),
		Area: &playv1.CastSpellRequest_Origin{Origin: &playv1.SpellOrigin{Col: 4, Row: 5}},
	}))
	if err != nil {
		t.Fatalf("CastSpell(the Drow's Faerie Fire at a point) error = %v", err)
	}
	// The cube of four squares around (4,5) holds Toren (6,5), Pensantus (5,5) and Brisa (5,6); the Drow (7,5) is out.
	if got := len(res.Msg.GetCast().GetTargets()); got != 3 || len(res.Msg.GetArea().GetSquares()) == 0 {
		t.Errorf("targets = %d, area = %v; want the three inside and the squares", got, res.Msg.GetArea())
	}
}
