package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/undotest"
)

// The rest of the area of a combat without a map: Spike Growth, the end of a zone, the options, who reads what, and the
// guards. These tests need the database (MEURPG_TEST_DATABASE_URL).

// spikesWithoutAMap has Toren cast Spike Growth listing the ogre, and gives the turn to who spends.
func spikesWithoutAMap(t *testing.T, on string) *cave {
	t.Helper()
	c := spikeCave(t)
	c.theatreZoneFight(t)
	c.castListed(t, c.caio, "Toren", spikeGrowthKey, 2, "Ogro")
	c.oneZone(t, c.master, spikeGrowthKey)
	c.passTo(t, c.get(t, c.master), on)
	return c
}

// A member that spends movement takes 2d4 for each whole 5 feet of the spend, in one damage.
func TestSpikeGrowthWithoutAMapHurtsAMemberByTheDistanceOfASpend(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, who string
		ft        int32
		dice      []int
	}{
		{"10 ft of a member", "Ogro", 10, []int{4}},
		{"15 ft of a member", "Ogro", 15, []int{6}},
		{"4 ft of a member", "Ogro", 4, nil},
		{"10 ft of a non-member", "Goblin", 10, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := spikesWithoutAMap(t, tc.who)
			c.mustSpend(t, c.master, c.get(t, c.master), tc.who, tc.ft)
			if got := c.spikeDamagesOf(t, tc.who); !slices.Equal(got, tc.dice) {
				t.Errorf("damages of %s = %v dice, want %v", tc.who, got, tc.dice)
			}
		})
	}
}

// A jump takes nothing from the spikes. It guards a behavior that holds with no zone too.
func TestGuardSpikeGrowthWithoutAMapLeavesAJumpAlone(t *testing.T) {
	t.Parallel()
	c := spikeCave(t)
	c.theatreZoneFight(t)
	c.castListed(t, c.caio, "Toren", spikeGrowthKey, 2, "Ogro")
	c.execSQL(t, `UPDATE combatants SET jump_long_dft = 200, jump_high_dft = 50 WHERE id = $1`, c.id(t, "Ogro"))
	c.passTo(t, c.get(t, c.master), "Ogro")
	if _, err := c.jumpSpend(t, c.master, c.get(t, c.master), "Ogro", playv1.JumpKind_JUMP_KIND_LONG, 100, running); err != nil {
		t.Fatalf("a jump of 10 ft error = %v", err)
	}
	if got := c.spikeDamagesOf(t, "Ogro"); len(got) != 0 {
		t.Errorf("damages after a jump = %v, want none", got)
	}
}

// A member that rides the one that walks is hurt by the same spend.
func TestSpikeGrowthWithoutAMapHurtsTheMemberThatRides(t *testing.T) {
	t.Parallel()
	c := spikeCave(t)
	c.theatreZoneFight(t)
	c.castListed(t, c.caio, "Toren", spikeGrowthKey, 2, "Ogro", "Goblin")
	c.execSQL(t, `UPDATE combatants SET mounted_on_id = $1 WHERE id = $2`, c.id(t, "Ogro"), c.id(t, "Goblin"))
	c.passTo(t, c.get(t, c.master), "Ogro")
	c.mustSpend(t, c.master, c.get(t, c.master), "Ogro", 10)
	for _, who := range []string{"Ogro", "Goblin"} {
		if got := c.spikeDamagesOf(t, who); !slices.Equal(got, []int{4}) {
			t.Errorf("damages of %s = %v dice, want one of 4", who, got)
		}
	}
}

// A creature in the air takes nothing from the spikes.
func TestGuardSpikeGrowthWithoutAMapLeavesACreatureInTheAirAlone(t *testing.T) {
	t.Parallel()
	c := spikesWithoutAMap(t, "Ogro")
	c.execSQL(t, `UPDATE combatants SET airborne = true, speed_fly_ft = 40 WHERE id = $1`, c.id(t, "Ogro"))
	c.mustSpend(t, c.master, c.get(t, c.master), "Ogro", 10)
	if got := c.spikeDamagesOf(t, "Ogro"); len(got) != 0 {
		t.Errorf("damages of a creature in the air = %v, want none", got)
	}
}

// A zone without a map ends with the concentration.
func TestAZoneWithoutAMapEndsWithTheConcentration(t *testing.T) {
	t.Parallel()
	c, _ := guardiansWithoutAMap(t)
	c.nextTurnOf(t, "Toren")
	c.castListed(t, c.caio, "Toren", blessKey, 1, "Toren")
	if zs := zonesOf(c.get(t, c.master), spiritGuardiansKey); len(zs) != 0 {
		t.Errorf("zones after another concentration = %v, want none", zs)
	}
}

// Grease without a map lasts ten rounds.
func TestAZoneWithoutAMapEndsByTime(t *testing.T) {
	t.Parallel()
	c := greaseCave(t)
	c.passTo(t, c.theatreZoneFight(t), "Pensantus")
	c.castListed(t, c.ana, "Pensantus", greaseKey, 1)
	c.oneZone(t, c.master, greaseKey)
	for range 9 {
		c.nextTurnOf(t, "Pensantus")
	}
	if zs := zonesOf(c.get(t, c.master), greaseKey); len(zs) != 1 {
		t.Fatalf("zones in round 10 = %v, want Grease", zs)
	}
	c.nextTurnOf(t, "Pensantus")
	if zs := zonesOf(c.get(t, c.master), greaseKey); len(zs) != 0 {
		t.Errorf("zones after ten rounds = %v, want none", zs)
	}
}

// The undo of the cast takes the zone and what its cast asked away.
func TestTheUndoOfACastWithoutAMapTakesTheZoneAway(t *testing.T) {
	t.Parallel()
	for name, spell := range map[string]string{"an area that waits": spiritGuardiansKey, "an area that asks at the cast": greaseKey} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := guardiansCave(t)
			c.theatreZoneFight(t)
			u, caster, slot := c.caio, "Toren", int32(3)
			var left undoDelta
			if spell == greaseKey {
				c.passTo(t, c.get(t, c.master), "Pensantus")
				u, caster, slot = c.ana, "Pensantus", 1
				// The save the cast asked keeps its line, as a Wall of Fire's does.
				left = deltaOf("+", "ana bia caio master", "", `log R1 EFFECT id=# Pensantus>Ogro key=spell:grease effect=COMBAT_LOG_EFFECT_CHANGE_SAVE_FAILED/zone_cast`)
			}
			w := newUndoWatch(t, c.armed)
			w.run(t, name, left, func() {
				c.castListed(t, u, caster, spell, slot, "Ogro")
				c.oneZone(t, c.master, spell)
			})
		})
	}
}

// A member that leaves the fight is in no list and asks nothing.
func TestAMemberRemovedFromACombatWithoutAMapIsNoLongerInside(t *testing.T) {
	t.Parallel()
	c := conjurerFight(t, "class:druid", moonbeamKey, true)
	c.toughen(t, "Goblin")
	c.castListed(t, c.master, conjurer, moonbeamKey, 2, "Ogro", "Goblin")
	c.wantMembers(t, c.oneZone(t, c.master, moonbeamKey), "Ogro", "Goblin")
	c.removeFromCombat(t, "Ogro")
	z := c.oneZone(t, c.master, moonbeamKey)
	c.wantMembers(t, z, "Goblin")
	c.h.roller.queue(5, 5, 5, 5)
	c.passTo(t, c.get(t, c.master), "Goblin")
	if n := c.reasonsCount(t, moonbeamKey, zoneStartLine); n != 1 {
		t.Errorf("%d zone_start lines, want 1, of the goblin", n)
	}
}

// Without a map the options say a zone spell keeps its area and whether its cast hits nobody, with no placement.
func TestTheTurnOptionsWithoutAMapSayWhatTheCastOfAZoneDoes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, spell, label string
		cave               func(t *testing.T) *cave
	}{
		{"Spirit Guardians", spiritGuardiansKey, "Toren", guardiansCave},
		{"Moonbeam", moonbeamKey, "Toren", druidCave},
		{"Cloudkill", cloudkillKey, "Pensantus", zoneCave},
		{"a table spell with a zone", tableSaveZone, "Pensantus", tableZoneCave},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := tc.cave(t)
			e := c.passTo(t, c.theatreZoneFight(t), tc.label)
			st := spellTargetsOf(c.mustOptions(t, c.playerOf(tc.label), e, tc.label), tc.spell)
			if st == nil {
				t.Fatalf("no options for %s", tc.spell)
			}
			if !st.GetKeepsArea() || !st.GetCastHitsNobody() || st.GetPlacement() != playv1.AreaPlacement_AREA_PLACEMENT_UNSPECIFIED || st.GetNearFt() != 0 {
				t.Errorf("options = keeps_area %v, cast_hits_nobody %v, placement %v, near_ft %d; want true, true, UNSPECIFIED, 0",
					st.GetKeepsArea(), st.GetCastHitsNobody(), st.GetPlacement(), st.GetNearFt())
			}
		})
	}
}

// zoneRead is a cast of the master's own caster without a map: only they may list a creature the players do not see.
type zoneRead struct {
	class, spell string
	slot         int32
	// spends has the goblin spend 10 feet on its turn.
	spends bool
}

// playersReads is what two players and the table screen read of the master's cast, field by
// field, with the hidden goblin listed or not. It also checks who the master and the players read inside.
func playersReadOfZone(t *testing.T, r zoneRead, listed bool) []string {
	t.Helper()
	c := conjurerFight(t, r.class, r.spell, true)
	c.hide(t, "Goblin")
	c.toughen(t, "Goblin")
	w := newUndoWatch(t, c.armed)
	targets := []string{"Ogro"}
	if listed {
		targets = append(targets, "Goblin")
	}
	c.castListed(t, c.master, conjurer, r.spell, r.slot, targets...)
	c.wantMembers(t, c.oneZone(t, c.master, r.spell), targets...)
	lines := c.whatPlayersRead(t, w, r.spell)
	c.h.roller.queue(slices.Repeat([]int{5}, 60)...)
	c.passTo(t, c.get(t, c.master), "Goblin")
	if r.spends {
		c.mustSpend(t, c.master, c.get(t, c.master), "Goblin", 10)
	}
	c.nextTurnOf(t, "Ogro")
	return append(lines, c.whatPlayersRead(t, w, r.spell)...)
}

// whatPlayersRead is the combat and its log as two players and the table screen read them now, where the ogre is the one
// member they are told of.
func (c *cave) whatPlayersRead(t *testing.T, w *undoWatch, spell string) []string {
	t.Helper()
	var lines []string
	for who, u := range map[string]*user{"caio": c.caio, "ana": c.ana} {
		c.wantMembers(t, c.oneZone(t, u, spell), "Ogro")
		read := proto.CloneOf(c.get(t, u))
		read.Revision = 0
		lines = append(lines, w.protoLines(t, who+"/combat", read)...)
		lines = append(lines, w.logLines(who, c.log(t, u, read))...)
	}
	lines = append(lines, w.protoLines(t, "screen", c.mustGetScreen(t))...)
	slices.Sort(lines)
	return lines
}

// A hidden member the master lists changes nothing a player or the table screen reads, at the cast or after its turn.
func TestAHiddenMemberWithoutAMapTellsThePlayersNothing(t *testing.T) {
	t.Parallel()
	for name, r := range map[string]zoneRead{
		"an area that waits":            {"class:cleric", spiritGuardiansKey, 3, false},
		"an area that asks each turn":   {"class:druid", moonbeamKey, 2, false},
		"an area that hurts who walks":  {"class:druid", spikeGrowthKey, 2, true},
		"an area that asks at the cast": {"class:wizard", greaseKey, 1, false},
		"an area whose cast hits":       {"class:wizard", webKey, 2, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			with, without := playersReadOfZone(t, r, true), playersReadOfZone(t, r, false)
			if d := undotest.Difference(unnumbered(without), unnumbered(with)); len(d) != 0 {
				t.Errorf("with the hidden goblin listed a player or the screen reads another thing:\n%v", d)
			}
		})
	}
}

// The area of a hidden caster is the master's alone, without a map too.
func TestTheZoneOfAHiddenCasterWithoutAMapReachesNoPlayer(t *testing.T) {
	t.Parallel()
	c := conjurerFight(t, "class:cleric", spiritGuardiansKey, false)
	c.castListed(t, c.master, conjurer, spiritGuardiansKey, 3, "Toren")
	z := c.oneZone(t, c.master, spiritGuardiansKey)
	c.wantMembers(t, z, "Toren")
	if z.GetVisibility() != playv1.SpellZoneVisibility_SPELL_ZONE_VISIBILITY_MASTER_ONLY {
		t.Errorf("visibility = %v, want MASTER_ONLY", z.GetVisibility())
	}
	for who, u := range map[string]*user{"caio": c.caio, "ana": c.ana, "bia": c.bia} {
		if zs := c.get(t, u).GetZones(); len(zs) != 0 {
			t.Errorf("%s reads the zones %v of a hidden caster", who, zs)
		}
	}
}

// A spell readied and released without a map lays its zone too.
func TestAReadiedZoneReleasedWithoutAMapLaysTheZone(t *testing.T) {
	t.Parallel()
	c := greaseCave(t)
	e := c.passTo(t, c.theatreZoneFight(t), "Pensantus")
	c.mustReady(t, c.ana, c.readySpell(t, e, "Pensantus", greaseKey, 1, "Ogro"))
	c.mustEndTurn(t, c.master, e)
	w := c.mustFire(t, e, "Pensantus")
	c.h.roller.queue(5, 5, 5)
	c.mustAnswer(t, c.ana, e, w.GetId(), withTargets(&playv1.SpellTarget{CombatantId: c.id(t, "Ogro")}))
	c.wantMembers(t, c.oneZone(t, c.master, greaseKey), "Ogro")
}

// Guard: Grease is one cube at a distance, so a cast on a map without a point is refused and lays nothing.
func TestGuardACastOnAMapWithoutAPointLaysNoZone(t *testing.T) {
	t.Parallel()
	c := greaseCave(t)
	c.passTo(t, c.zoneFight(t), "Pensantus")
	if _, err := c.castAt(t, c.ana, "Pensantus", greaseKey, 1, nil, "Ogro"); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("CastSpell(Grease) on a map with no point error = %v, want invalid_argument", err)
	}
	if zs := c.get(t, c.master).GetZones(); len(zs) != 0 {
		t.Errorf("zones = %v, want none: no point was chosen on a map", zs)
	}
}

// Guard: without a map Cloudkill keeps its members and gets no square through the caster's turns.
func TestGuardCloudkillWithoutAMapDoesNotDrift(t *testing.T) {
	t.Parallel()
	c := zoneCave(t)
	c.passTo(t, c.theatreZoneFight(t), "Pensantus")
	c.castListed(t, c.ana, "Pensantus", cloudkillKey, 5, "Ogro")
	read := func() (inside []string) {
		for _, z := range zonesOf(c.get(t, c.master), cloudkillKey) {
			if len(z.GetSquares()) != 0 {
				t.Errorf("squares = %v, want none", z.GetSquares())
			}
			inside = append(inside, z.GetOccupantIds()...)
		}
		return inside
	}
	before := read()
	c.h.roller.queue(5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5)
	c.nextTurnOf(t, "Pensantus")
	if after := read(); !slices.Equal(after, before) {
		t.Errorf("members after the caster's turn = %v, were %v", after, before)
	}
}
