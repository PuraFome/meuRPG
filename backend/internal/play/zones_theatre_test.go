package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A combat without a map keeps a spell's area as a list of members: the zone has no squares, and the creatures the cast
// listed are who is inside it. These tests need the database (MEURPG_TEST_DATABASE_URL). Most casters are an NPC, so
// that one fixture gives any spell list; the fight is the cave's ogre and goblin, both revealed.

const (
	conjurer      = "Conjuradora"
	stinkingSlot  = int32(3)
	zoneCastLine  = "zone_cast"
	zoneStartLine = "zone_start"
	zoneEndLine   = "zone_end"
)

// theatreCast is one zone spell and who casts it.
type theatreCast struct {
	name  string
	spell string
	class string // the NPC caster's class; "" is Pensantus of tableZoneCave
	slot  int32
}

func theatreCasts() []theatreCast {
	return []theatreCast{
		{"Grease", greaseKey, "class:wizard", 1},
		{"Entangle", entangleKey, "class:druid", 1},
		{"Web", webKey, "class:wizard", 2},
		{"Spirit Guardians", spiritGuardiansKey, "class:cleric", 3},
		{"Moonbeam", moonbeamKey, "class:druid", 2},
		{"Cloudkill", cloudkillKey, "class:wizard", 5},
		{"Stinking Cloud", stinkingCloudKey, "class:wizard", stinkingSlot},
		{"Spike Growth", spikeGrowthKey, "class:druid", 2},
		{"Wall of Fire", wallOfFireKey, "class:wizard", 4},
		{"Silence", silenceKey, "class:cleric", 2},
		{"Fog Cloud", fogCloudKey, "class:wizard", 1},
		{"a table spell with a zone", tableSaveZone, "", 2},
	}
}

// conjurerFight is a combat without a map where the NPC Conjuradora, of the class and level 9 with the one spell, is on
// turn. The players read her only when revealed is true.
func conjurerFight(t *testing.T, class, spell string, revealed bool) *cave {
	t.Helper()
	c := zoneCave(t)
	npc := c.master.npcSpellcaster(t, c.campaignID, conjurer, class, 9, []string{spell})
	reveal := []string{"Ogro", "Goblin"}
	if revealed {
		reveal = append(reveal, conjurer)
	}
	c.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: npc.GetId()}, {CharacterId: c.ogre.GetId()}, {CharacterId: c.goblins.GetId()}},
		npcRolls: []int{20, 2, 2},
		players:  map[string]int32{"Toren": 1, "Pensantus": 1, "Brisa": 1},
		reveal:   reveal,
		theatre:  true,
	})
	if got := c.get(t, c.master).GetCurrentCombatantId(); got != c.id(t, conjurer) {
		t.Fatalf("the turn is not the caster's")
	}
	return c
}

// theatreSetup is the fight of a row, with who casts and as whom.
func theatreSetup(t *testing.T, tc theatreCast) (c *cave, u *user, caster string) {
	t.Helper()
	if tc.class != "" {
		c = conjurerFight(t, tc.class, tc.spell, true)
		return c, c.master, conjurer
	}
	c = tableZoneCave(t)
	c.passTo(t, c.theatreZoneFight(t), "Pensantus")
	return c, c.ana, "Pensantus"
}

// castListed casts without a point, listing the creatures, with passing dice queued for whatever the cast rolls.
func (c *cave) castListed(t *testing.T, u *user, caster, spell string, slot int32, targets ...string) *playv1.CastSpellResponse {
	t.Helper()
	c.h.roller.queue(5, 5, 5, 5, 5, 5, 5, 5, 5, 5)
	res, err := c.castAt(t, u, caster, spell, slot, nil, targets...)
	if err != nil {
		t.Fatalf("CastSpell(%s) without a map listing %v error = %v", spell, targets, err)
	}
	return res
}

// wantMembers checks that who u reads inside the zone is the labels, in any order.
func (c *cave) wantMembers(t *testing.T, z *playv1.SpellZone, labels ...string) {
	t.Helper()
	want := make([]string, 0, len(labels))
	for _, l := range labels {
		want = append(want, c.id(t, l))
	}
	got := slices.Clone(z.GetOccupantIds())
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("members of %s = %v, want %v (%v)", z.GetSpellKey(), got, want, labels)
	}
}

// reasonsCount is how many lines of the spell's zone the master reads with the reason.
func (c *cave) reasonsCount(t *testing.T, spell, reason string) int {
	t.Helper()
	n := 0
	for _, r := range c.zoneReasons(t, spell) {
		if r == reason {
			n++
		}
	}
	return n
}

// toughen gives the combatant hit points that outlast the damage of a cast.
func (c *cave) toughen(t *testing.T, label string) {
	t.Helper()
	c.execSQL(t, `UPDATE combatants SET hp_current = 90, hp_max = 90 WHERE id = $1`, c.id(t, label))
}

// Every zone spell cast without a map leaves one zone with no square, whose members are the listed creatures.
func TestACastWithoutAMapLeavesOneZoneOfTheListedCreatures(t *testing.T) {
	t.Parallel()
	for _, tc := range theatreCasts() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, u, caster := theatreSetup(t, tc)
			c.toughen(t, "Goblin")
			c.castListed(t, u, caster, tc.spell, tc.slot, "Ogro", "Goblin")
			z := c.oneZone(t, c.master, tc.spell)
			if len(z.GetSquares()) != 0 {
				t.Errorf("squares = %v, want none: there is no map", z.GetSquares())
			}
			c.wantMembers(t, z, "Ogro", "Goblin")
		})
	}
}

// hitsNobody checks that the cast answered no save and no damage, and nobody was asked or hurt.
func (c *cave) hitsNobody(t *testing.T, res *playv1.CastSpellResponse, spell string) {
	t.Helper()
	for _, tg := range res.GetCast().GetTargets() {
		if tg.GetSave() != nil || tg.GetPendingDamageId() != "" {
			t.Errorf("target of the answer = %v, want no save and no damage", tg)
		}
	}
	if n := len(res.GetCast().GetPendingDamages()); n != 0 {
		t.Errorf("the answer has %d pending damages, want none", n)
	}
	if w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); w != nil {
		t.Errorf("a save window %v, want none", w)
	}
	if cur, _, _ := c.hp(t, "Ogro"); cur != 59 {
		t.Errorf("the ogre has %d hit points, want 59: the cast hits nobody", cur)
	}
	if lines := c.zoneLines(t, c.master, spell); len(lines) != 0 {
		t.Errorf("lines of the zone = %v, want none", lines)
	}
}

// The cast without a map asks what it asks on a map: Grease and Entangle ask their save, Wall of Fire hits who it holds.
func TestACastWithoutAMapAsksAtTheCastWhatItAsksOnAMap(t *testing.T) {
	t.Parallel()
	for _, tc := range theatreCasts() {
		if !slices.Contains([]string{greaseKey, entangleKey, wallOfFireKey}, tc.spell) {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, u, caster := theatreSetup(t, tc)
			c.castListed(t, u, caster, tc.spell, tc.slot, "Ogro")
			c.oneZone(t, c.master, tc.spell)
			if n := c.reasonsCount(t, tc.spell, zoneCastLine); n != 1 {
				t.Errorf("%d zone_cast lines, want 1 for the listed ogre", n)
			}
			if cur, _, _ := c.hp(t, "Ogro"); tc.spell == wallOfFireKey && cur >= 59 {
				t.Errorf("the ogre in the wall has %d hit points, want it hurt at the cast", cur)
			}
		})
	}
}

func TestACastWithoutAMapOfAnAreaThatWaitsHitsNobody(t *testing.T) {
	t.Parallel()
	waits := []string{spiritGuardiansKey, moonbeamKey, cloudkillKey, stinkingCloudKey, spikeGrowthKey, silenceKey, fogCloudKey}
	for _, tc := range theatreCasts() {
		if !slices.Contains(waits, tc.spell) {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, u, caster := theatreSetup(t, tc)
			res := c.castListed(t, u, caster, tc.spell, tc.slot, "Ogro")
			c.oneZone(t, c.master, tc.spell)
			c.hitsNobody(t, res, tc.spell)
		})
	}
}

// A cast that lists nobody lays an empty zone.
func TestACastWithoutAMapListingNobodyLaysAnEmptyZone(t *testing.T) {
	t.Parallel()
	for _, tc := range theatreCasts() {
		if !slices.Contains([]string{greaseKey, webKey, spiritGuardiansKey, moonbeamKey}, tc.spell) {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, u, caster := theatreSetup(t, tc)
			c.castListed(t, u, caster, tc.spell, tc.slot)
			c.wantMembers(t, c.oneZone(t, c.master, tc.spell))
		})
	}
}

// The start of a member's turn asks the save and the damage as on a map, once for each turn; a non-member is not asked.
func TestTheStartOfAMembersTurnWithoutAMapAsksOncePerTurn(t *testing.T) {
	t.Parallel()
	for _, tc := range theatreCasts() {
		if !slices.Contains([]string{spiritGuardiansKey, moonbeamKey}, tc.spell) {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			wantAskedAtEachStart(t, tc)
		})
	}
}

func wantAskedAtEachStart(t *testing.T, tc theatreCast) {
	t.Helper()
	c, u, caster := theatreSetup(t, tc)
	if tc.spell == spiritGuardiansKey { // it spares the caster's allies, so an enemy of the ogre casts it
		c, caster = zoneCave(t), "Toren"
		c.theatreZoneFight(t)
		u = c.caio
	}
	c.castListed(t, u, caster, tc.spell, tc.slot, "Ogro")
	c.oneZone(t, c.master, tc.spell)
	c.h.roller.queue(5, 5, 5, 5)
	c.passTo(t, c.get(t, c.master), "Ogro")
	cur, _, _ := c.hp(t, "Ogro")
	if n := c.reasonsCount(t, tc.spell, zoneStartLine); n != 1 || cur >= 59 {
		t.Errorf("after the ogre's turn began: %d zone_start lines and %d hit points, want 1 and damage", n, cur)
	}
	c.nextTurnOf(t, "Goblin")
	if got, _, _ := c.hp(t, "Goblin"); got != 7 || c.reasonsCount(t, tc.spell, zoneStartLine) != 1 {
		t.Errorf("the goblin, not listed, has %d hit points, want 7 and no line", got)
	}
	c.h.roller.queue(5, 5, 5, 5)
	c.nextTurnOf(t, "Ogro")
	if n := c.reasonsCount(t, tc.spell, zoneStartLine); n != 2 {
		t.Errorf("%d zone_start lines after two turns of the ogre, want 2", n)
	}
}

// The end of a member's turn asks as on a map; a non-member ends its turn unasked.
func TestTheEndOfAMembersTurnWithoutAMapAsks(t *testing.T) {
	t.Parallel()
	for _, tc := range theatreCasts() {
		if !slices.Contains([]string{greaseKey, wallOfFireKey}, tc.spell) {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, u, caster := theatreSetup(t, tc)
			c.castListed(t, u, caster, tc.spell, tc.slot, "Ogro")
			c.oneZone(t, c.master, tc.spell)
			c.h.roller.queue(5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5)
			c.passTo(t, c.get(t, c.master), "Ogro")
			if _, err := c.endTurn(t, c.master, c.get(t, c.master), true); err != nil {
				t.Fatalf("EndTurn() error = %v", err)
			}
			if n := c.reasonsCount(t, tc.spell, zoneEndLine); n != 1 {
				t.Errorf("%d zone_end lines after the ogre's turn, want 1", n)
			}
			c.nextTurnOf(t, "Goblin") // the ogre may have had another turn on the way
			before := c.reasonsCount(t, tc.spell, zoneEndLine)
			if _, err := c.endTurn(t, c.master, c.get(t, c.master), true); err != nil {
				t.Fatalf("EndTurn() error = %v", err)
			}
			if n := c.reasonsCount(t, tc.spell, zoneEndLine); n != before {
				t.Errorf("%d zone_end lines after the goblin's turn, want %d: it is no member", n, before)
			}
		})
	}
}

// guardiansWithoutAMap has Toren cast Spirit Guardians listing the ogre and Brisa, his ally. It also answers the
// ogre's speed before the cast.
func guardiansWithoutAMap(t *testing.T) (c *cave, ogreFt int32) {
	t.Helper()
	c = zoneCave(t)
	ogreFt = byLabel(t, c.theatreZoneFight(t), "Ogro").GetSpeedFt()
	c.castListed(t, c.caio, "Toren", spiritGuardiansKey, 3, "Ogro", "Brisa")
	c.wantMembers(t, c.oneZone(t, c.master, spiritGuardiansKey), "Ogro", "Brisa")
	return c, ogreFt
}

// A spared creature is a member and is never asked.
func TestASparedMemberWithoutAMapIsNotAsked(t *testing.T) {
	t.Parallel()
	c, _ := guardiansWithoutAMap(t)
	before := c.vitals(t, c.bri).GetHitPointsCurrent()
	c.passTo(t, c.get(t, c.master), "Brisa")
	if got := c.vitals(t, c.bri).GetHitPointsCurrent(); got != before || c.reasonsCount(t, spiritGuardiansKey, zoneStartLine) != 0 {
		t.Errorf("Brisa, an ally, has %d hit points (was %d) after her turn began, want no save and no damage", got, before)
	}
}

// Spirit Guardians halves the movement of a member it does not spare, in the view and in what SpendMovement takes, with
// no effect card; an ally keeps the whole speed.
func TestSpiritGuardiansWithoutAMapHalvesAMembersSpeed(t *testing.T) {
	t.Parallel()
	c, full := guardiansWithoutAMap(t)
	c.passTo(t, c.get(t, c.master), "Ogro")
	ogre := byLabel(t, c.get(t, c.master), "Ogro")
	if full == 0 || ogre.GetMovementLeftDft() != full*5 {
		t.Errorf("the ogre of speed %d ft has %d tenths left, want half (%d)", full, ogre.GetMovementLeftDft(), full*5)
	}
	if cardOf(t, ogre, spiritGuardiansKey) != nil {
		t.Error("the ogre has a card of the spell, want none: the membership slows it")
	}
	if _, err := c.spend(t, c.master, c.get(t, c.master), "Ogro", full/2+5); err == nil {
		t.Errorf("SpendMovement(%d ft) was taken, want it refused past half of %d", full/2+5, full)
	}
	c.mustSpend(t, c.master, c.get(t, c.master), "Ogro", full/2)
	c.nextTurnOf(t, "Brisa")
	brisa := byLabel(t, c.get(t, c.master), "Brisa")
	if brisa.GetMovementLeftDft() != brisa.GetSpeedFt()*10 {
		t.Errorf("Brisa, an ally, has %d tenths left of %d ft, want all", brisa.GetMovementLeftDft(), brisa.GetSpeedFt())
	}
}

// silenceWithoutAMap has Toren cast Silence listing the ogre and Brisa.
func silenceWithoutAMap(t *testing.T) *cave {
	t.Helper()
	c := silenceCave(t)
	c.theatreZoneFight(t)
	c.castListed(t, c.caio, "Toren", silenceKey, 2, "Ogro", "Brisa")
	c.oneZone(t, c.master, silenceKey)
	return c
}

// Standing up costs half of the speed the member has in the area, not half of its whole one.
func TestAMemberOfSpiritGuardiansWithoutAMapStandsUpAtItsHalvedSpeed(t *testing.T) {
	t.Parallel()
	c, ogreFt := guardiansWithoutAMap(t)
	c.h.roller.queue(5, 5, 5, 5)
	e := c.passTo(t, c.get(t, c.master), "Ogro")
	c.execSQL(t, `UPDATE combatants SET conditions = array_append(conditions, 'condition:prone') WHERE id = $1`, c.id(t, "Ogro"))
	if _, err := c.standUp(t, c.master, e, "Ogro"); err != nil {
		t.Fatalf("StandUp() error = %v", err)
	}
	if got, want := byLabel(t, c.get(t, c.master), "Ogro").GetMovementLeftDft(), ogreFt*10/4; got != want {
		t.Errorf("movement left = %d tenths of a foot, want %d: a speed of %d ft halved, less half of it", got, want, ogreFt)
	}
}

// Who the area spares and who it has asked this turn are the master's alone.
func TestOnlyTheMasterReadsWhoAnAreaWithoutAMapSparesAndAsked(t *testing.T) {
	t.Parallel()
	c, _ := guardiansWithoutAMap(t)
	c.h.roller.queue(5, 5, 5, 5)
	c.passTo(t, c.get(t, c.master), "Ogro")
	z := c.oneZone(t, c.master, spiritGuardiansKey)
	if !slices.Contains(z.GetSparedIds(), c.id(t, "Brisa")) || slices.Contains(z.GetSparedIds(), c.id(t, "Ogro")) {
		t.Errorf("spared = %v, want Brisa and not the ogre", z.GetSparedIds())
	}
	if want := []string{c.id(t, "Ogro")}; !slices.Equal(z.GetCaughtIds(), want) {
		t.Errorf("asked this turn = %v, want the ogre alone %v", z.GetCaughtIds(), want)
	}
	for who, u := range map[string]*user{"the caster's player": c.caio, "another player": c.ana} {
		if p := c.oneZone(t, u, spiritGuardiansKey); len(p.GetSparedIds())+len(p.GetCaughtIds()) != 0 {
			t.Errorf("%s reads spared %v and asked %v, want neither", who, p.GetSparedIds(), p.GetCaughtIds())
		}
	}
}

// A member of Silence is deafened and cannot cast a verbal spell; who is not one is neither.
func TestSilenceWithoutAMapDeafensAndMutesItsMembers(t *testing.T) {
	t.Parallel()
	c := silenceWithoutAMap(t)
	e := c.get(t, c.master)
	for label, want := range map[string]bool{"Ogro": true, "Brisa": true, "Toren": false, "Pensantus": false, "Goblin": false} {
		if got := hasCondition(e, t, label, conditionDeafened); got != want {
			t.Errorf("%s deafened = %v, want %v", label, got, want)
		}
	}
	c.passTo(t, e, "Brisa")
	_, err := c.castArea(t, c.bia, "Brisa", sacredFlame, nil, nil, nil, func(r *playv1.CastSpellRequest) {
		r.Targets = []*playv1.SpellTarget{{CombatantId: c.id(t, "Goblin")}}
	})
	if connect.CodeOf(err) != connect.CodeFailedPrecondition || !strings.Contains(err.Error(), "verbal") {
		t.Errorf("a verbal cantrip of a member: error = %v, want failed_precondition for the verbal component", err)
	}
}

// Thunder does nothing to a member of Silence, and a caster outside it casts.
func TestSilenceWithoutAMapMakesItsMembersImmuneToThunder(t *testing.T) {
	t.Parallel()
	c := silenceWithoutAMap(t)
	c.passTo(t, c.get(t, c.master), "Pensantus")
	res := c.castListed(t, c.ana, "Pensantus", thunderwave, 1, "Ogro")
	if len(res.GetCast().GetPendingDamages()) == 0 {
		t.Fatalf("Thunderwave from outside the sphere = %v, want a damage to roll", res.GetCast())
	}
	c.h.roller.queue(6, 6)
	c.mustDamage(t, c.ana, c.get(t, c.ana), res.GetCast().GetPendingDamages()[0].GetId(), inAppDamage)
	if cur, _, _ := c.hp(t, "Ogro"); cur != 59 {
		t.Errorf("the ogre, a member, has %d hit points, want 59: immune to thunder", cur)
	}
}
