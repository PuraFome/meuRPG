package play

import (
	"slices"
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The options, the preview, what each viewer reads of a sphere and the sphere in a combat without a map. These tests
// need the database (MEURPG_TEST_DATABASE_URL).

func TestTheTurnOptionsSayTheSphereHitsNobodyAndAsksWhoIsNear(t *testing.T) {
	t.Parallel()
	c := sphereCave(t)
	e := c.zoneFight(t)
	st := spellTargetsOf(c.mustOptions(t, c.caio, e, "Toren"), flamingSphereKey)
	if !st.GetKeepsArea() || !st.GetCastHitsNobody() || st.GetNearFt() != 5 {
		t.Errorf("options = keeps_area %v, cast_hits_nobody %v, near_ft %d; want true, true, 5", st.GetKeepsArea(), st.GetCastHitsNobody(), st.GetNearFt())
	}
	if st.GetPlacement() != playv1.AreaPlacement_AREA_PLACEMENT_POINT || st.GetRangeFt() != 60 {
		t.Errorf("options = placement %v, range %d; want a point within 60 feet", st.GetPlacement(), st.GetRangeFt())
	}
}

// The preview answers the near squares, and its targets are the creatures near that the viewer sees.
func TestThePreviewOfTheSphereShowsTheNearSquaresAndWhoIsNearAndSeen(t *testing.T) {
	t.Parallel()
	c := sphereCave(t)
	c.sphereFight(t)
	res := c.mustPreviewSphere(t, c.caio, 13, 7)
	if got := squareKeys(res.GetSquares()); !slices.Equal(got, [][2]int32{{13, 7}}) {
		t.Errorf("squares = %v, want the picked square", got)
	}
	if got := squareKeys(res.GetNearSquares()); !slices.Equal(got, openCorridor()) {
		t.Errorf("near squares = %v, want the open ones around it", got)
	}
	if got := labelsOfTargets(res); !slices.Equal(got, []string{"Goblin"}) {
		t.Errorf("targets = %v, want the goblin alone", got)
	}
	c.setHidden(t, c.get(t, c.master), "Goblin")
	if got := labelsOfTargets(c.mustPreviewSphere(t, c.caio, 13, 7)); len(got) != 0 {
		t.Errorf("targets of the player = %v, want none: the goblin is hidden", got)
	}
	if got := labelsOfTargets(c.mustPreviewSphere(t, c.master, 13, 7)); !slices.Equal(got, []string{"Goblin"}) {
		t.Errorf("targets of the master = %v, want the goblin", got)
	}
}

// sphereView is the fight of the check with the ogre hidden on the other side of the sphere, and the sphere cast.
func sphereView(t *testing.T) *cave {
	t.Helper()
	c := sphereCave(t)
	c.sphereFight(t)
	c.mustMove(t, c.master, "Ogro", 11, 7) // columns 11 and 12: near the sphere at 13, not on it
	c.setHidden(t, c.get(t, c.master), "Ogro")
	c.castSphere(t, 2, 13, 7)
	return c
}

func wantSphere(t *testing.T, who string, c *cave, z *playv1.SpellZone) {
	t.Helper()
	if z.GetSpellNamePt() != "Esfera Flamejante" || z.GetShape() != rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_SPHERE || z.GetSizeFt() != 5 {
		t.Errorf("%s: zone = %v, want Esfera Flamejante, a sphere of 5 ft", who, z)
	}
	if z.GetOwnerCombatantId() != c.id(t, "Toren") {
		t.Errorf("%s: owner = %s, want Toren", who, z.GetOwnerCombatantId())
	}
	if got := squareKeys(z.GetNearSquares()); !slices.Equal(got, openCorridor()) {
		t.Errorf("%s: near squares = %v, want the open ones around it", who, got)
	}
}

// The master and the caster's player read the numbers of the sphere; the master alone reads his calls, and the hidden
// creature near is the master's too.
func TestTheSphereAsTheMasterAndTheCasterRead(t *testing.T) {
	t.Parallel()
	c := sphereView(t)
	for _, tt := range []struct {
		who    string
		u      *user
		master bool
		near   []string
	}{{"master", c.master, true, []string{"Goblin", "Ogro"}}, {"caio", c.caio, false, []string{"Goblin"}}} {
		z := c.oneZone(t, tt.u, flamingSphereKey)
		wantSphere(t, tt.who, c, z)
		if z.GetMovement() != playv1.SpellZoneMovement_SPELL_ZONE_MOVEMENT_BONUS_ACTION || z.GetMoveRangeFt() != 30 || !slices.Equal(z.GetCatches(), []string{"turn_end"}) {
			t.Errorf("%s: movement %v, range %d, catches %v; want a bonus action, 30 ft, turn_end", tt.who, z.GetMovement(), z.GetMoveRangeFt(), z.GetCatches())
		}
		c.wantIDs(t, tt.who+" near", z.GetNearIds(), tt.near...)
		c.wantIDs(t, tt.who+" occupants", z.GetOccupantIds())
		wantCalls(t, tt.who, z, tt.master)
	}
}

func wantCalls(t *testing.T, who string, z *playv1.SpellZone, master bool) {
	t.Helper()
	calls := []string{}
	for _, n := range z.GetNotes() {
		if strings.HasPrefix(n, "master_") {
			calls = append(calls, n)
		}
	}
	slices.Sort(calls)
	want := []string{}
	if master {
		want = []string{"master_ignites", "master_sphere_light"}
	}
	if !slices.Equal(calls, want) {
		t.Errorf("%s: calls = %v, want %v", who, calls, want)
	}
}

// Another player reads the name, the shape, the caster and who is near that they see, and no number.
func TestTheSphereAsAnotherPlayerReads(t *testing.T) {
	t.Parallel()
	c := sphereView(t)
	z := c.oneZone(t, c.ana, flamingSphereKey)
	wantSphere(t, "ana", c, z)
	if !z.GetDetailsHidden() || z.GetSaveAbility() != "" || z.SaveDc != nil || z.GetDamageDice() != "" || len(z.GetCatches()) != 0 {
		t.Errorf("ana reads numbers of the sphere: %v", z)
	}
	c.wantIDs(t, "ana near", z.GetNearIds(), "Goblin")
	wantCalls(t, "ana", z, false)
}

// Without a map the listed creatures are near the sphere, not inside it: the end of the turn asks them, and the
// master's edit adds and removes. A creature listed as inside is taken as near.
func TestASphereWithoutAMapListsWhoIsNearIt(t *testing.T) {
	t.Parallel()
	c := conjurerFight(t, "class:druid", flamingSphereKey, true)
	res, err := c.castAt(t, c.master, conjurer, flamingSphereKey, 2, nil, "Ogro")
	if err != nil {
		t.Fatalf("CastSpell() without a map error = %v", err)
	}
	c.hitsNobody(t, res, flamingSphereKey)
	z := c.oneZone(t, c.master, flamingSphereKey)
	c.wantIDs(t, "near", z.GetNearIds(), "Ogro")
	c.wantIDs(t, "occupants", z.GetOccupantIds())
	if len(z.GetNearSquares()) != 0 || len(z.GetSquares()) != 0 {
		t.Errorf("squares = %v, near squares = %v, want none without a map", z.GetSquares(), z.GetNearSquares())
	}
	c.toughen(t, "Ogro")
	c.passTo(t, c.get(t, c.master), "Ogro")
	c.h.roller.queue(5, 2, 3)
	c.endTurnNow(t, c.master)
	c.wantHP(t, "Ogro", 90-5)

	c.wantAdded(t, c.mustSetMembers(t, flamingSphereKey, c.nearMembers(t, "Ogro", "Goblin")), map[string]playv1.SpellZoneMemberOutcome{"Goblin": notAsked})
	c.wantIDs(t, "near after the edit", c.oneZone(t, c.master, flamingSphereKey).GetNearIds(), "Ogro", "Goblin")
	c.mustSetMembers(t, flamingSphereKey, c.nearMembers(t, "Goblin"))
	c.wantIDs(t, "near after the removal", c.oneZone(t, c.master, flamingSphereKey).GetNearIds(), "Goblin")
	c.mustSetMembers(t, flamingSphereKey, append(c.nearMembers(t, "Goblin"), c.members(t, "Ogro")...))
	after := c.oneZone(t, c.master, flamingSphereKey)
	c.wantIDs(t, "near with one listed as inside", after.GetNearIds(), "Ogro", "Goblin")
	c.wantIDs(t, "occupants with one listed as inside", after.GetOccupantIds())
}
