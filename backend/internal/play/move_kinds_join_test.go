package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// Who is in the air comes from the speeds a creature arrives with: joining,
// being summoned, taking and leaving a form. Nothing here writes airborne by
// SQL. These tests need the database (MEURPG_TEST_DATABASE_URL).

// newcomer is the label of the first combatant of after that before did not have.
func newcomer(t *testing.T, before, after *playv1.Encounter) string {
	t.Helper()
	had := labels(before)
	for _, l := range labels(after) {
		if !slices.Contains(had, l) {
			return l
		}
	}
	t.Fatalf("nobody joined: %v", labels(after))
	return ""
}

// joinedMonster is the cave's fight with one monster of the key added to it.
func joinedMonster(t *testing.T, key string) (*cave, string) {
	t.Helper()
	c := newCave(t)
	c.terrain.paintDifficult(grid.Square{Col: 10, Row: 7})
	e := c.fight(t)
	res := c.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) { r.CreatureKey, r.Count = key, 1 })
	return c, newcomer(t, e, res.GetEncounter())
}

// Red: an owl (walk 5 ft, fly 60 ft) joins in the air and pays the line over
// difficult terrain.
func TestAMonsterThatJoinsWithAFlySpeedIsInTheAir(t *testing.T) {
	t.Parallel()
	c, owl := joinedMonster(t, "monster:owl")
	if !c.who(t, c.master, owl).GetAirborne() {
		t.Error("the owl joined on the ground, want in the air")
	}
	c.mustMove(t, c.master, owl, 9, 7)
	c.passTo(t, c.get(t, c.master), owl)
	if _, err := c.move(t, c.master, owl, 10, 7); err != nil {
		t.Fatalf("MoveCombatant(%s) error = %v", owl, err)
	}
	if got := c.rideRowOf(t, owl).UsedDft; got != 50 {
		t.Errorf("the owl used %d, want 50", got)
	}
}

// Red: an invisible stalker (walk 50 ft, fly 50 ft, hover) is in the air and has
// no way to choose: walking is invalid, its own square included.
func TestAHoveringMonsterHasNoWayToChoose(t *testing.T) {
	t.Parallel()
	c, stalker := joinedMonster(t, "monster:invisible-stalker")
	c.mustMove(t, c.master, stalker, 9, 7)
	c.passTo(t, c.get(t, c.master), stalker)
	if !c.who(t, c.master, stalker).GetAirborne() {
		t.Error("the stalker joined on the ground, want in the air")
	}
	options := func(m playv1.MoveMode) (*connect.Response[playv1.GetMoveOptionsResponse], error) {
		return c.master.combat.GetMoveOptions(t.Context(), connect.NewRequest(&playv1.GetMoveOptionsRequest{
			CampaignId: c.campaignID, EncounterId: c.get(t, c.master).GetId(), CombatantId: c.id(t, stalker), Mode: m,
		}))
	}
	_, err := options(modeWalk)
	wantCode(t, "a hovering creature's walking options", err, connect.CodeInvalidArgument)
	res, err := options(playv1.MoveMode_MOVE_MODE_UNSPECIFIED)
	if err != nil {
		t.Fatalf("GetMoveOptions error = %v", err)
	}
	if res.Msg.GetModeChoice() {
		t.Error("mode_choice = true, want false")
	}
	_, err = c.move(t, c.master, stalker, 10, 7, inMode(modeWalk))
	wantCode(t, "a hovering creature's walk", err, connect.CodeInvalidArgument)
	_, err = c.move(t, c.master, stalker, 9, 7, inMode(modeWalk))
	wantCode(t, "a hovering creature's landing", err, connect.CodeInvalidArgument)
}

// A character whose fly speed comes from the sheet joins in the air when it flies
// at least as fast as it walks (30 ft). Red for 60 ft; control for 15 ft.
func TestACharacterJoinsInTheAirOrNotByItsSpeeds(t *testing.T) {
	t.Parallel()
	for fly, air := range map[string]bool{"15": false, "60": true} {
		t.Run(fly, func(t *testing.T) {
			t.Parallel()
			a := fxTable(t, fxTrait("Asas da Mesa", &rulesv1.TableEffect{Type: "modifier", Target: "speed.fly", Mode: "set", Value: fly}))
			fxFight(t, a)
			who := byLabel(t, a.get(t, a.master), "Ragna")
			if who.GetSpeedFlyFt() == 0 {
				t.Fatal("premise: Ragna joined with no fly speed")
			}
			if who.GetAirborne() != air {
				t.Errorf("fly %s: airborne = %v, want %v", fly, who.GetAirborne(), air)
			}
		})
	}
}

// Red: a summoned giant eagle (walk 10 ft, fly 80 ft) arrives in the air.
func TestASummonedFlierIsInTheAir(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	e := a.toSalvia(t, a.summonersFight(t))
	const eagle = "monster:giant-eagle"
	res, err := a.cast(t, a.bia, e, "Sálvia", conjureAnimals, slotOfLevel(3), nil, func(r *playv1.CastSpellRequest) {
		r.Roll = &playv1.CastSpellRequest_D20Face{D20Face: 10}
		r.Summon = &playv1.SummonChoice{Option: 1, CreatureKeys: []string{eagle, eagle}}
	})
	if err != nil {
		t.Fatalf("CastSpell(Conjure Animals) error = %v", err)
	}
	label := newcomer(t, e, res.GetEncounter())
	if !byLabel(t, a.get(t, a.master), label).GetAirborne() {
		t.Errorf("%s arrived on the ground, want in the air", label)
	}
}

// owlDruid is the shapers' fight with a druid of level 8, who may take a flying
// form, turned into an owl.
func owlDruid(t *testing.T) (*shapers, *playv1.Encounter) {
	t.Helper()
	s := newShapersAt(t, 8)
	e := s.fight(t)
	s.mustAssume(t, s.bia, s.bri, "monster:owl")
	return s, e
}

func wantDruidAir(t *testing.T, s *shapers, what string, air bool) {
	t.Helper()
	if got := byLabel(t, s.get(t, s.master), "Sálvia").GetAirborne(); got != air {
		t.Errorf("%s: airborne = %v, want %v", what, got, air)
	}
}

// Red: taking a form and leaving it set airborne from the new speeds, and each
// undo puts the old one back.
func TestAFormSetsWhoIsInTheAir(t *testing.T) {
	t.Parallel()
	s, e := owlDruid(t)
	wantDruidAir(t, s, "as an owl", true)
	s.mustLeave(t, s.bia, s.bri)
	wantDruidAir(t, s, "back in her own form", false)
	s.undoLast(t, e)
	wantDruidAir(t, s, "the leaving undone", true)
	s.undoLast(t, e)
	wantDruidAir(t, s, "the form undone", false)
}

// Red: the undo of leaving a form gives back the airborne of the form as it was,
// an owl that had landed, not the one its speeds would give.
func TestTheUndoOfLeavingAFormKeepsItLanded(t *testing.T) {
	t.Parallel()
	s, e := owlDruid(t)
	wantDruidAir(t, s, "as an owl", true)
	if _, err := s.master.combat.MoveCombatant(t.Context(), connect.NewRequest(&playv1.MoveCombatantRequest{
		CampaignId: s.campaignID, EncounterId: e.GetId(), CombatantId: s.id(t, "Sálvia"), IdempotencyKey: newKey(), Col: 6, Row: 4, Forced: true, Mode: modeWalk,
	})); err != nil {
		t.Fatalf("MoveCombatant() error = %v", err)
	}
	wantDruidAir(t, s, "landed", false)
	s.mustLeave(t, s.bia, s.bri)
	s.undoLast(t, e)
	wantDruidAir(t, s, "the leaving undone", false)
}
