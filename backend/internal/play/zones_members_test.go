package play

import (
	"errors"
	"slices"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master's edit of who is in an area of a combat without a map (SetSpellZoneMembers). These tests need the database
// (MEURPG_TEST_DATABASE_URL). Most casters are the master's own NPC, so that a hidden creature can be listed.

const (
	saveAsked    = playv1.SpellZoneMemberOutcome_SPELL_ZONE_MEMBER_OUTCOME_SAVE_ASKED
	askedAlready = playv1.SpellZoneMemberOutcome_SPELL_ZONE_MEMBER_OUTCOME_ASKED_ALREADY
	notAsked     = playv1.SpellZoneMemberOutcome_SPELL_ZONE_MEMBER_OUTCOME_NOT_ASKED
	damageDue    = playv1.SpellZoneMemberOutcome_SPELL_ZONE_MEMBER_OUTCOME_DAMAGE_DUE

	blockedMembersChanged = playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ZONE_MEMBERS_CHANGED
	restrainedCondition   = "condition:restrained"
)

// members is the list of the creatures with these labels, all inside the area.
func (c *cave) members(t *testing.T, labels ...string) []*playv1.SpellZoneMember {
	t.Helper()
	out := []*playv1.SpellZoneMember{}
	for _, l := range labels {
		out = append(out, &playv1.SpellZoneMember{CombatantId: c.id(t, l)})
	}
	return out
}

// nearMembers is members, each in the second group.
func (c *cave) nearMembers(t *testing.T, labels ...string) []*playv1.SpellZoneMember {
	t.Helper()
	out := c.members(t, labels...)
	for _, m := range out {
		m.Near = true
	}
	return out
}

// membersNow is the zone's list as the master reads it: what an edit sends as `seen`.
func (c *cave) membersNow(t *testing.T, spell string) []*playv1.SpellZoneMember {
	t.Helper()
	z := c.oneZone(t, c.master, spell)
	out := []*playv1.SpellZoneMember{}
	for _, id := range z.GetOccupantIds() {
		out = append(out, &playv1.SpellZoneMember{CombatantId: id})
	}
	for _, id := range z.GetNearIds() {
		out = append(out, &playv1.SpellZoneMember{CombatantId: id, Near: true})
	}
	return out
}

// membersRequest is the edit of the only zone of the spell, over the list the master reads now.
func (c *cave) membersRequest(t *testing.T, spell string, list []*playv1.SpellZoneMember) *playv1.SetSpellZoneMembersRequest {
	t.Helper()
	return &playv1.SetSpellZoneMembersRequest{
		CampaignId: c.campaignID, EncounterId: c.get(t, c.master).GetId(), ZoneId: c.oneZone(t, c.master, spell).GetId(),
		Members: list, Seen: c.membersNow(t, spell), IdempotencyKey: newKey(),
	}
}

func setMembers(t *testing.T, u *user, req *playv1.SetSpellZoneMembersRequest) (*playv1.SetSpellZoneMembersResponse, error) {
	t.Helper()
	res, err := u.combat.SetSpellZoneMembers(t.Context(), connect.NewRequest(req))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

// mustSetMembers has the master set the list, with passing dice queued for whatever the catches roll.
func (c *cave) mustSetMembers(t *testing.T, spell string, list []*playv1.SpellZoneMember) *playv1.SetSpellZoneMembersResponse {
	t.Helper()
	req := c.membersRequest(t, spell, list)
	c.h.roller.queue(5, 5, 5, 5, 5, 5)
	res, err := setMembers(t, c.master, req)
	if err != nil {
		t.Fatalf("SetSpellZoneMembers(%s) error = %v", spell, err)
	}
	return res
}

// wantAdded checks what the edit says each added creature was brought, by label.
func (c *cave) wantAdded(t *testing.T, res *playv1.SetSpellZoneMembersResponse, want map[string]playv1.SpellZoneMemberOutcome) {
	t.Helper()
	ids := map[string]playv1.SpellZoneMemberOutcome{}
	for label, o := range want {
		ids[c.id(t, label)] = o
	}
	got := map[string]playv1.SpellZoneMemberOutcome{}
	for _, a := range res.GetAdded() {
		got[a.GetCombatantId()] = a.GetOutcome()
	}
	if len(got) != len(res.GetAdded()) || len(got) != len(ids) {
		t.Fatalf("added = %v, want %v", res.GetAdded(), want)
	}
	for id, o := range ids {
		if got[id] != o {
			t.Errorf("added = %v, want %v", res.GetAdded(), want)
		}
	}
}

// moonbeamListing is the fight of the NPC druid who cast Moonbeam listing the labels.
func moonbeamListing(t *testing.T, labels ...string) *cave {
	t.Helper()
	c := conjurerFight(t, "class:druid", moonbeamKey, true)
	c.toughen(t, "Goblin")
	c.castListed(t, c.master, conjurer, moonbeamKey, 2, labels...)
	return c
}

// A player is refused before anything is looked up, with ids that exist and ids that do not.
func TestSetSpellZoneMembersIsTheMastersAlone(t *testing.T) {
	t.Parallel()
	c := moonbeamListing(t, "Ogro")
	known := c.membersRequest(t, moonbeamKey, c.members(t, "Ogro", "Goblin"))
	missing := proto.CloneOf(known)
	missing.EncounterId, missing.ZoneId = newKey(), newKey()
	for name, req := range map[string]*playv1.SetSpellZoneMembersRequest{"real ids": known, "unknown ids": missing} {
		for who, u := range map[string]*user{"caio": c.caio, "ana": c.ana} {
			_, err := setMembers(t, u, proto.CloneOf(req))
			wantCode(t, who+" with "+name, err, connect.CodePermissionDenied)
		}
	}
	_, err := setMembers(t, c.master, missing)
	wantCode(t, "the master with unknown ids", err, connect.CodeNotFound)
	c.wantMembers(t, c.oneZone(t, c.master, moonbeamKey), "Ogro")
}

func TestSetSpellZoneMembersRefusesACombatWithAMap(t *testing.T) {
	t.Parallel()
	c := greaseCave(t)
	c.castGrease(t, greaseOrigin)
	z := c.oneZone(t, c.master, greaseKey)
	_, err := setMembers(t, c.master, &playv1.SetSpellZoneMembersRequest{
		CampaignId: c.campaignID, EncounterId: c.get(t, c.master).GetId(), ZoneId: z.GetId(),
		Members: c.members(t, "Ogro"), IdempotencyKey: newKey(),
	})
	wantBlockedBy(t, "SetSpellZoneMembers on a map", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_THEATRE_ONLY)
}

func TestSetSpellZoneMembersRefusesAnEndedCombat(t *testing.T) {
	t.Parallel()
	c := moonbeamListing(t, "Ogro")
	req := c.membersRequest(t, moonbeamKey, c.members(t, "Goblin"))
	c.endEncounter(t, c.get(t, c.master))
	_, err := setMembers(t, c.master, req)
	wantCode(t, "SetSpellZoneMembers after the combat", err, connect.CodeFailedPrecondition)
}

// manyMembers is n creatures with IDs nobody has.
func manyMembers(n int) []*playv1.SpellZoneMember {
	out := make([]*playv1.SpellZoneMember, n)
	for i := range out {
		out[i] = &playv1.SpellZoneMember{CombatantId: newKey()}
	}
	return out
}

func TestSetSpellZoneMembersRefusesABadList(t *testing.T) {
	t.Parallel()
	for name, edit := range map[string]func(*testing.T, *cave, *playv1.SetSpellZoneMembersRequest){
		"201 members": func(_ *testing.T, _ *cave, r *playv1.SetSpellZoneMembersRequest) { r.Members = manyMembers(201) },
		"201 seen":    func(_ *testing.T, _ *cave, r *playv1.SetSpellZoneMembersRequest) { r.Seen = manyMembers(201) },
		"a repeated id": func(t *testing.T, c *cave, r *playv1.SetSpellZoneMembersRequest) {
			t.Helper()
			r.Members = c.members(t, "Ogro", "Goblin", "Goblin")
		},
		"near on a zone with no second group": func(t *testing.T, c *cave, r *playv1.SetSpellZoneMembersRequest) {
			t.Helper()
			r.Members = c.nearMembers(t, "Ogro")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := moonbeamListing(t, "Ogro")
			req := c.membersRequest(t, moonbeamKey, c.members(t, "Ogro"))
			edit(t, c, req)
			_, err := setMembers(t, c.master, req)
			wantCode(t, "SetSpellZoneMembers", err, connect.CodeInvalidArgument)
			c.wantMembers(t, c.oneZone(t, c.master, moonbeamKey), "Ogro")
		})
	}
}

// guardiansOfTheConjurer is the fight of the NPC cleric who cast Spirit Guardians listing the labels. The ogre and the
// goblin are on her side; goblinParty puts the goblin on the party's before the cast.
func guardiansOfTheConjurer(t *testing.T, goblinParty bool, labels ...string) *cave {
	t.Helper()
	c := conjurerFight(t, "class:cleric", spiritGuardiansKey, true)
	if goblinParty {
		c.setSide(t, "Goblin", playv1.CombatantSide_COMBATANT_SIDE_PARTY)
	}
	c.castListed(t, c.master, conjurer, spiritGuardiansKey, 3, labels...)
	return c
}

func (c *cave) setSide(t *testing.T, label string, side playv1.CombatantSide) {
	t.Helper()
	if _, err := c.master.combat.SetCombatantSide(t.Context(), connect.NewRequest(&playv1.SetCombatantSideRequest{
		CampaignId: c.campaignID, EncounterId: c.get(t, c.master).GetId(), CombatantId: c.id(t, label), Side: side, IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("SetCombatantSide(%s) error = %v", label, err)
	}
}

func TestSetSpellZoneMembersRefusesToAddASparedCreature(t *testing.T) {
	t.Parallel()
	c := guardiansOfTheConjurer(t, false, "Toren")
	_, err := setMembers(t, c.master, c.membersRequest(t, spiritGuardiansKey, c.members(t, "Toren", "Ogro")))
	wantCode(t, "adding the ogre, an ally", err, connect.CodeInvalidArgument)
	c.wantMembers(t, c.oneZone(t, c.master, spiritGuardiansKey), "Toren")
}

// A listed creature that became spared since leaves with the next edit, without an error.
func TestSetSpellZoneMembersDropsAListedCreatureThatIsSparedNow(t *testing.T) {
	t.Parallel()
	c := guardiansOfTheConjurer(t, true, "Toren", "Goblin")
	c.setSide(t, "Goblin", playv1.CombatantSide_COMBATANT_SIDE_ENEMY)
	res := c.mustSetMembers(t, spiritGuardiansKey, c.members(t, "Toren", "Goblin"))
	c.wantAdded(t, res, nil)
	c.wantMembers(t, c.oneZone(t, c.master, spiritGuardiansKey), "Toren")
}

// wantMembersChanged checks the refusal of an edit over another list and that nothing was written: the members are
// these and no creature was asked.
func (c *cave) wantMembersChanged(t *testing.T, err error, ids []string, lines int, members ...string) {
	t.Helper()
	b := wantBlockedBy(t, "SetSpellZoneMembers", err, blockedMembersChanged)
	if !slices.Equal(b.GetCombatantIds(), ids) {
		t.Errorf("combatant_ids = %v, want %v", b.GetCombatantIds(), ids)
	}
	c.wantMembers(t, c.oneZone(t, c.master, moonbeamKey), members...)
	if got := len(c.zoneLines(t, c.master, moonbeamKey)); got != lines {
		t.Errorf("%d lines of the zone, want %d: nothing is written", got, lines)
	}
}

func TestSetSpellZoneMembersRefusesACombatantNotInTheFight(t *testing.T) {
	t.Parallel()
	c := moonbeamListing(t, "Ogro")
	goblin := c.id(t, "Goblin")
	req := c.membersRequest(t, moonbeamKey, c.members(t, "Ogro", "Goblin"))
	c.removeFromCombat(t, "Goblin")
	lines := len(c.zoneLines(t, c.master, moonbeamKey))
	_, err := setMembers(t, c.master, req)
	c.wantMembersChanged(t, err, []string{goblin}, lines, "Ogro")

	stranger := newKey()
	req = c.membersRequest(t, moonbeamKey, []*playv1.SpellZoneMember{{CombatantId: stranger}})
	_, err = setMembers(t, c.master, req)
	c.wantMembersChanged(t, err, []string{stranger}, lines, "Ogro")
}

func TestSetSpellZoneMembersRefusesASeenListThatIsNotTheZones(t *testing.T) {
	t.Parallel()
	c := moonbeamListing(t, "Ogro")
	lines := len(c.zoneLines(t, c.master, moonbeamKey))
	req := c.membersRequest(t, moonbeamKey, c.members(t, "Goblin"))
	req.Seen = nil
	_, err := setMembers(t, c.master, req)
	c.wantMembersChanged(t, err, nil, lines, "Ogro")
}

// The caster moves the area between the opening of the sheet and its save.
func TestSetSpellZoneMembersAfterTheCastersMove(t *testing.T) {
	t.Parallel()
	c := moonbeamListing(t, "Ogro")
	c.nextTurnOf(t, conjurer)
	req := c.membersRequest(t, moonbeamKey, c.members(t, "Ogro"))
	c.h.roller.queue(5, 5, 5, 5)
	if _, err := c.moveListed(t, c.master, moonbeamKey, []string{"Goblin"}, byCaster()); err != nil {
		t.Fatalf("MoveSpellZone() without a map error = %v", err)
	}
	lines := len(c.zoneLines(t, c.master, moonbeamKey))
	_, err := setMembers(t, c.master, req)
	c.wantMembersChanged(t, err, nil, lines, "Goblin")
}

// What entering the list brings, for each kind of area.
func TestSetSpellZoneMembersSaysWhatEachAddedCreatureWasBrought(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		class, spell string
		slot         int32
		want         playv1.SpellZoneMemberOutcome
		lines        int
	}{
		"Moonbeam asks its save":     {"class:druid", moonbeamKey, 2, saveAsked, 1},
		"Entangle asks nothing":      {"class:druid", entangleKey, 1, notAsked, 0},
		"Spike Growth asks nothing":  {"class:druid", spikeGrowthKey, 2, notAsked, 0},
		"Grease asks its save":       {"class:wizard", greaseKey, 1, saveAsked, 1},
		"Wall of Fire burns at once": {"class:wizard", wallOfFireKey, 4, damageDue, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := conjurerFight(t, tt.class, tt.spell, true)
			c.toughen(t, "Goblin")
			c.castListed(t, c.master, conjurer, tt.spell, tt.slot)
			res := c.mustSetMembers(t, tt.spell, c.members(t, "Ogro"))
			c.wantAdded(t, res, map[string]playv1.SpellZoneMemberOutcome{"Ogro": tt.want})
			c.wantMembers(t, c.oneZone(t, c.master, tt.spell), "Ogro")
			if n := c.reasonsCount(t, tt.spell, "zone_enter"); n != tt.lines {
				t.Errorf("%d zone_enter lines, want %d", n, tt.lines)
			}
		})
	}
}

func TestSetSpellZoneMembersAsksAPlayersCharacter(t *testing.T) {
	t.Parallel()
	c := druidCave(t)
	c.theatreZoneFight(t)
	c.castListed(t, c.caio, "Toren", moonbeamKey, 2)
	res := c.mustSetMembers(t, moonbeamKey, c.members(t, "Pensantus"))
	c.wantAdded(t, res, map[string]playv1.SpellZoneMemberOutcome{"Pensantus": saveAsked})
	if c.windowOf(t, c.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) == nil {
		t.Error("Pensantus's player is asked no save")
	}
}

// A creature is caught once for each turn: taken out and put back, it was asked already.
func TestSetSpellZoneMembersCatchesOncePerTurn(t *testing.T) {
	t.Parallel()
	c := moonbeamListing(t)
	c.toughen(t, "Ogro")
	c.wantAdded(t, c.mustSetMembers(t, moonbeamKey, c.members(t, "Ogro")), map[string]playv1.SpellZoneMemberOutcome{"Ogro": saveAsked})
	after, _, _ := c.hp(t, "Ogro")
	if after >= 90 {
		t.Errorf("the ogre has %d hit points, want it hurt by the catch", after)
	}
	c.wantAdded(t, c.mustSetMembers(t, moonbeamKey, c.members(t)), nil)
	c.wantMembers(t, c.oneZone(t, c.master, moonbeamKey))
	c.wantAdded(t, c.mustSetMembers(t, moonbeamKey, c.members(t, "Ogro")), map[string]playv1.SpellZoneMemberOutcome{"Ogro": askedAlready})
	if got, _, _ := c.hp(t, "Ogro"); got != after || c.reasonsCount(t, moonbeamKey, "zone_enter") != 1 {
		t.Errorf("the ogre has %d hit points (was %d), want one catch in the turn", got, after)
	}
}

// Who is taken out gets nothing, and keeps what holds it.
func TestSetSpellZoneMembersTakingOutKeepsTheRestraint(t *testing.T) {
	t.Parallel()
	c := conjurerFight(t, "class:druid", entangleKey, true)
	c.h.roller.queue(1, 1, 1, 1, 1, 1)
	if _, err := c.castAt(t, c.master, conjurer, entangleKey, 1, nil, "Ogro"); err != nil {
		t.Fatalf("CastSpell(Entangle) error = %v", err)
	}
	if !hasCondition(c.get(t, c.master), t, "Ogro", restrainedCondition) {
		t.Fatal("the ogre is not restrained: the row proves nothing")
	}
	lines := len(c.zoneLines(t, c.master, entangleKey))
	c.wantAdded(t, c.mustSetMembers(t, entangleKey, c.members(t)), nil)
	c.wantMembers(t, c.oneZone(t, c.master, entangleKey))
	if !hasCondition(c.get(t, c.master), t, "Ogro", restrainedCondition) {
		t.Error("the ogre taken out is no longer restrained")
	}
	if got := len(c.zoneLines(t, c.master, entangleKey)); got != lines+1 {
		t.Errorf("%d lines of the zone, want the %d before and the edit's", got, lines)
	}
}

func (c *cave) wantNear(t *testing.T, spell string, labels ...string) {
	t.Helper()
	want := []string{}
	for _, l := range labels {
		want = append(want, c.id(t, l))
	}
	if got := c.oneZone(t, c.master, spell).GetNearIds(); !slices.Equal(got, want) {
		t.Errorf("near = %v, want %v", got, want)
	}
}

// Wall of Fire has a second group: near asks nothing now and burns at the end of the turn, inside burns on entering.
func TestSetSpellZoneMembersMovesBetweenTheSidesOfAWall(t *testing.T) {
	t.Parallel()
	c := conjurerFight(t, "class:wizard", wallOfFireKey, true)
	c.toughen(t, "Ogro")
	c.toughen(t, "Goblin")
	c.castListed(t, c.master, conjurer, wallOfFireKey, 4)
	near := func() *playv1.SetSpellZoneMembersResponse {
		return c.mustSetMembers(t, wallOfFireKey, c.nearMembers(t, "Ogro"))
	}
	inside := func() *playv1.SetSpellZoneMembersResponse {
		return c.mustSetMembers(t, wallOfFireKey, c.members(t, "Ogro"))
	}
	c.wantAdded(t, near(), map[string]playv1.SpellZoneMemberOutcome{"Ogro": notAsked})
	c.wantNear(t, wallOfFireKey, "Ogro")
	if got := c.pendingDiceOf(t, "Ogro", wallOfFireKey); len(got) != 0 {
		t.Errorf("damages of a creature that went near = %v, want none", got)
	}
	c.passTo(t, c.get(t, c.master), "Ogro")
	if _, err := c.endTurn(t, c.master, c.get(t, c.master), true); err != nil {
		t.Fatalf("EndTurn() error = %v", err)
	}
	if n := c.reasonsCount(t, wallOfFireKey, zoneEndLine); n != 1 {
		t.Errorf("%d zone_end lines, want 1: near the wall burns at the end of the turn", n)
	}
	before := len(c.pendingDiceOf(t, "Ogro", wallOfFireKey))
	c.wantAdded(t, inside(), map[string]playv1.SpellZoneMemberOutcome{"Ogro": damageDue})
	c.wantNear(t, wallOfFireKey)
	if got := len(c.pendingDiceOf(t, "Ogro", wallOfFireKey)); got != before+1 {
		t.Errorf("%d damages waiting, want %d: entering the wall burns", got, before+1)
	}
	c.wantAdded(t, near(), map[string]playv1.SpellZoneMemberOutcome{"Ogro": notAsked})
	c.wantAdded(t, inside(), map[string]playv1.SpellZoneMemberOutcome{"Ogro": askedAlready})
}

// The same key answers the same and asks nobody twice.
func TestSetSpellZoneMembersIsIdempotent(t *testing.T) {
	t.Parallel()
	c := moonbeamListing(t)
	req := c.membersRequest(t, moonbeamKey, c.members(t, "Ogro"))
	c.h.roller.queue(5, 5, 5, 5, 5, 5)
	first, err := setMembers(t, c.master, proto.CloneOf(req))
	if err != nil {
		t.Fatalf("SetSpellZoneMembers() error = %v", err)
	}
	hp, _, _ := c.hp(t, "Ogro")
	second, err := setMembers(t, c.master, proto.CloneOf(req))
	if err != nil {
		t.Fatalf("SetSpellZoneMembers() again error = %v", err)
	}
	if !proto.Equal(first, second) {
		t.Errorf("the retry answers %v, want %v", second, first)
	}
	if got, _, _ := c.hp(t, "Ogro"); got != hp || c.reasonsCount(t, moonbeamKey, "zone_enter") != 1 {
		t.Errorf("the ogre has %d hit points (was %d), want one catch", got, hp)
	}
	// The same key with another list is another request.
	other := proto.CloneOf(req)
	other.Members = c.members(t)
	_, err = setMembers(t, c.master, other)
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Errorf("a reused key with another list: error = %v, want a refusal", err)
	}
}
