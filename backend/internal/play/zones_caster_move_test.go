package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/undotest"
	"github.com/PuraFome/meuRPG/backend/internal/play/live"
)

// The caster moves the Moonbeam on their own turn (#1636): what the zone says to who may move it, the
// move of the caster's player, the master's "Agir por" (by_caster), which spends the caster's action and
// holds the range, the card's "Mover", which does neither, and the undo of them all. The fixture is
// druidCave with zoneFight: Toren (5,7) casts the beam at (18,7), and row 7 is open.

// casterBeam is druidCave with the Moonbeam cast by Toren at (18,7), still on the casting turn.
func casterBeam(t *testing.T) (*cave, *playv1.SpellZone) {
	t.Helper()
	c := druidCave(t)
	c.zoneFight(t)
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(18, 7), nil)
	z := c.oneZone(t, c.master, moonbeamKey)
	return c, z
}

// nextBeam is casterBeam on Toren's next turn, with the action free.
func nextBeam(t *testing.T) (*cave, *playv1.SpellZone) {
	t.Helper()
	c, z := casterBeam(t)
	c.nextTurnOf(t, "Toren")
	return c, z
}

// byCaster marks a move as the master's "Agir por", with the rules confirmed.
func byCaster(rules ...playv1.MasterRule) func(*playv1.MoveSpellZoneRequest) {
	return func(r *playv1.MoveSpellZoneRequest) { r.ByCaster, r.ConfirmedRules = true, rules }
}

func (c *cave) moveBeam(t *testing.T, u *user, zone string, col, row int32, edit ...func(*playv1.MoveSpellZoneRequest)) (*playv1.MoveSpellZoneResponse, error) {
	t.Helper()
	req := &playv1.MoveSpellZoneRequest{
		CampaignId: c.campaignID, EncounterId: c.get(t, c.master).GetId(), ZoneId: zone, Origin: at(col, row), IdempotencyKey: newKey(),
	}
	for _, e := range edit {
		e(req)
	}
	res, err := u.combat.MoveSpellZone(t.Context(), connect.NewRequest(req))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func (c *cave) mustMoveBeam(t *testing.T, u *user, zone string, col, row int32, edit ...func(*playv1.MoveSpellZoneRequest)) {
	t.Helper()
	if _, err := c.moveBeam(t, u, zone, col, row, edit...); err != nil {
		t.Fatalf("MoveSpellZone(%d,%d) error = %v", col, row, err)
	}
}

// wantBeamAt checks where the master reads the beam and whether Toren's action is used.
func (c *cave) wantBeamAt(t *testing.T, col int32, actionUsed bool) {
	t.Helper()
	if got := c.oneZone(t, c.master, moonbeamKey).GetOrigin().GetCol(); got != col {
		t.Errorf("the beam stands at column %d, want %d", got, col)
	}
	if got := byLabel(t, c.get(t, c.master), "Toren").GetActionUsed(); got != actionUsed {
		t.Errorf("Toren's action used = %v, want %v", got, actionUsed)
	}
}

// wantMoveSays checks what one reader's zone says of the move by hand.
func wantMoveSays(t *testing.T, who string, z *playv1.SpellZone, rangeFt int32, offered bool, blockedBy playv1.EncounterBlockedReason) {
	t.Helper()
	if z.GetMoveRangeFt() != rangeFt || z.GetMoveOffered() != offered || z.GetMoveBlocked() != blockedBy {
		t.Errorf("%s reads move_range_ft %d, move_offered %v, move_blocked %v, want %d, %v, %v",
			who, z.GetMoveRangeFt(), z.GetMoveOffered(), z.GetMoveBlocked(), rangeFt, offered, blockedBy)
	}
}

func wantCatches(t *testing.T, who string, z *playv1.SpellZone, keys ...string) {
	t.Helper()
	got := slices.Sorted(slices.Values(z.GetCatches()))
	if !slices.Equal(got, slices.Sorted(slices.Values(keys))) {
		t.Errorf("%s reads catches %v, want %v", who, got, keys)
	}
}

const unblocked = playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_UNSPECIFIED

const usedAction = playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ACTION_USED

// wantBeamSays checks the beam as the master and Toren's player read it, and that another player gets
// no number and no offer of it.
func (c *cave) wantBeamSays(t *testing.T, offered bool, blockedBy playv1.EncounterBlockedReason) {
	t.Helper()
	for who, u := range map[string]*user{"the master": c.master, "the caster's player": c.caio} {
		z := c.oneZone(t, u, moonbeamKey)
		wantMoveSays(t, who, z, 60, offered, blockedBy)
		wantCatches(t, who, z, "enter", "start")
	}
	other := c.oneZone(t, c.ana, moonbeamKey)
	wantMoveSays(t, "another player", other, 0, false, unblocked)
	wantCatches(t, "another player", other)
	if !other.GetDetailsHidden() {
		t.Error("another player reads the beam's details, want them hidden")
	}
}

// The zone says whether the caster can move it now: offered on the caster's own turn alone, blocked once
// the action is used, with its range and its catches for the master and the caster's player only.
func TestTheBeamSaysWhoMayMoveItNow(t *testing.T) {
	t.Parallel()
	c, _ := casterBeam(t)
	c.wantBeamSays(t, true, usedAction) // the cast used the action
	c.nextTurnOf(t, "Toren")
	c.wantBeamSays(t, true, unblocked)
	c.passTo(t, c.get(t, c.master), "Pensantus")
	c.wantBeamSays(t, false, unblocked)
}

// wantNotMovedByHand checks a zone no action moves: no range and no offer, and its catches for who reads
// its numbers.
func (c *cave) wantNotMovedByHand(t *testing.T, spell string, owner *user, catches ...string) {
	t.Helper()
	for who, u := range map[string]*user{"the master": c.master, "the caster's player": owner} {
		z := c.oneZone(t, u, spell)
		wantMoveSays(t, who, z, 0, false, unblocked)
		wantCatches(t, who, z, catches...)
	}
	wantCatches(t, "another player", c.oneZone(t, c.bia, spell))
}

// A zone that is not moved by hand has no range and is offered to nobody; it says when it catches.
func TestAZoneNotMovedByHandOffersNoMove(t *testing.T) {
	t.Parallel()
	t.Run("spirit guardians", func(t *testing.T) {
		t.Parallel()
		c := zoneCave(t)
		c.zoneFight(t)
		c.castSpiritGuardians(t, 3)
		c.wantNotMovedByHand(t, spiritGuardiansKey, c.caio, "enter", "start")
	})
	for name, spell := range map[string]struct {
		key  string
		slot int32
	}{"web": {webKey, 2}, "cloudkill": {cloudkillKey, 5}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := zoneCave(t)
			c.passTo(t, c.zoneFight(t), "Pensantus")
			c.mustCastArea(t, c.ana, "Pensantus", spell.key, slotOfLevel(spell.slot), at(18, 7), nil)
			c.wantNotMovedByHand(t, spell.key, c.ana, "enter", "start")
		})
	}
	t.Run("wall of fire", func(t *testing.T) {
		t.Parallel()
		c := wallCave(t)
		c.wallFight(t)
		c.h.roller.queue(20, 1, 1, 1, 1, 1)
		if _, err := c.castWall(t, 4, northWall(playv1.WallSide_WALL_SIDE_RIGHT)); err != nil {
			t.Fatalf("CastSpell() error = %v", err)
		}
		c.wantNotMovedByHand(t, wallOfFireKey, c.ana, "enter", "turn_end")
	})
}

// The move of the caster's player spends the action, holds the 60 feet and asks the save of who comes in.
func TestTheCastersPlayerMovesTheBeamWithAnActionAndARange(t *testing.T) {
	t.Parallel()
	c, z := nextBeam(t)
	_, err := c.moveBeam(t, c.caio, z.GetId(), 3, 7) // 75 feet
	if b := wantEncounterBlocked(t, err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_TARGET_OUT_OF_REACH); b.GetMissingFt() != 15 {
		t.Errorf("missing_ft = %d, want 15", b.GetMissingFt())
	}
	c.wantBeamAt(t, 18, false)
	c.mustMoveBeam(t, c.caio, z.GetId(), 12, 7) // onto Pensantus
	c.wantBeamAt(t, 12, true)
	w := c.windowOf(t, c.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil {
		t.Fatal("Pensantus's player is not asked the save of the beam that came over them")
	}
	c.h.roller.queue(5, 5) // the beam's damage: the save is answered, so that nothing waits for the second move
	if _, err := c.rollEffectSave(t, c.ana, c.get(t, c.master), w.GetId(), effectSaveFace(20)); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	_, err = c.moveBeam(t, c.caio, z.GetId(), 13, 7)
	wantEncounterBlocked(t, err, usedAction)
	wantMoveSays(t, "the caster's player after the move", c.oneZone(t, c.caio, moonbeamKey), 60, true, usedAction)
}

// "Agir por" spends the caster's action.
func TestActingForTheCasterSpendsTheCastersAction(t *testing.T) {
	t.Parallel()
	c, z := nextBeam(t)
	c.mustMoveBeam(t, c.master, z.GetId(), 14, 7, byCaster())
	c.wantBeamAt(t, 14, true)
}

// A spent action or a range the master goes past in "Agir por" is one warning with nothing written, and
// goes through confirmed.
func TestActingForTheCasterWarnsBeforeGoingPastARule(t *testing.T) {
	t.Parallel()
	actionBreak, rangeBreak := brk(ruleActionUsed, 0, ""), brk(ruleSpellRange, 15, "")
	for name, tt := range map[string]struct {
		setup  func(*testing.T) (*cave, *playv1.SpellZone)
		col    int32
		spent  bool
		breaks []*playv1.MasterRuleBreak
	}{
		"the action used": {casterBeam, 14, true, []*playv1.MasterRuleBreak{actionBreak}},
		"past the range":  {nextBeam, 3, false, []*playv1.MasterRuleBreak{rangeBreak}},
		"both":            {casterBeam, 3, true, []*playv1.MasterRuleBreak{actionBreak, rangeBreak}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, z := tt.setup(t)
			events := c.events(t)
			_, err := c.moveBeam(t, c.master, z.GetId(), tt.col, 7, byCaster())
			wantMasterWarned(t, "MoveSpellZone by_caster", err, tt.breaks...)
			if got := c.events(t); got != events {
				t.Errorf("%d events after the warning, want %d", got, events)
			}
			c.wantBeamAt(t, 18, tt.spent)
			c.mustMoveBeam(t, c.master, z.GetId(), tt.col, 7, byCaster(rulesOf(tt.breaks)...))
			c.wantBeamAt(t, tt.col, true)
		})
	}
}

// Off the caster's turn "Agir por" moves nothing, whatever is confirmed.
func TestActingForTheCasterNeedsTheCastersTurn(t *testing.T) {
	t.Parallel()
	c, z := casterBeam(t)
	c.passTo(t, c.get(t, c.master), "Pensantus")
	_, err := c.moveBeam(t, c.master, z.GetId(), 14, 7, byCaster(ruleActionUsed, ruleSpellRange))
	wantEncounterBlocked(t, err, blockedNotYourTurn)
	c.wantBeamAt(t, 18, true)
}

// The card's "Mover" of the master stays free: any turn, any distance, no action.
func TestTheCardsMoveStaysFree(t *testing.T) {
	t.Parallel()
	c, z := nextBeam(t)
	c.mustMoveBeam(t, c.master, z.GetId(), 1, 7) // 85 feet away, over nobody
	c.wantBeamAt(t, 1, false)
	c.passTo(t, c.get(t, c.master), "Pensantus")
	c.mustMoveBeam(t, c.master, z.GetId(), 18, 7)
	if got := c.oneZone(t, c.master, moonbeamKey).GetOrigin().GetCol(); got != 18 {
		t.Errorf("the beam stands at column %d, want 18", got)
	}
}

// A player's by_caster changes nothing of their call.
func TestAPlayersByCasterIsThePlainMove(t *testing.T) {
	t.Parallel()
	c, z := nextBeam(t)
	_, err := c.moveBeam(t, c.caio, z.GetId(), 3, 7, byCaster())
	wantEncounterBlocked(t, err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_TARGET_OUT_OF_REACH)
	c.mustMoveBeam(t, c.caio, z.GetId(), 14, 7, byCaster())
	c.wantBeamAt(t, 14, true)
}

// A player goes past no rule: confirmed_rules is refused and nothing changes.
func TestAPlayersConfirmedRulesAreRefused(t *testing.T) {
	t.Parallel()
	c, z := nextBeam(t)
	events := c.events(t)
	_, err := c.moveBeam(t, c.caio, z.GetId(), 14, 7, byCaster(ruleActionUsed))
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("error = %v, want permission_denied", err)
	}
	if got := c.events(t); got != events {
		t.Errorf("%d events after the refusal, want %d", got, events)
	}
	c.wantBeamAt(t, 18, false)
}

// The line of a move past a rule keeps it, for the master and the caster's player alone.
func TestTheLineOfAMovePastARuleKeepsItForTheCaster(t *testing.T) {
	t.Parallel()
	c, z := casterBeam(t)
	c.mustMoveBeam(t, c.master, z.GetId(), 14, 7, byCaster(ruleActionUsed))
	e := c.get(t, c.master)
	wantKept(t, "the master", c.loggedRules(t, c.master, e), ruleActionUsed)
	wantKept(t, "the caster's player", c.loggedRules(t, c.caio, e), ruleActionUsed)
	wantKept(t, "another player", c.loggedRules(t, c.ana, e))
}

// The undo of a move by hand puts the zone back on its squares with its marks, gives the action back and
// takes back what its catches did.
func TestUndoOfAMoveByHandPutsEverythingBack(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		byPlayer bool
		edit     []func(*playv1.MoveSpellZoneRequest)
		col      int32
	}{
		"the caster's, over nobody":          {true, nil, 15},
		"the caster's, over an NPC":          {true, nil, 8},
		"the caster's, over a player":        {true, nil, 12},
		"acting for the caster, over an NPC": {false, []func(*playv1.MoveSpellZoneRequest){byCaster()}, 8},
		"the card's, over an NPC":            {false, nil, 8},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, z := nextBeam(t)
			u := c.master
			if tt.byPlayer {
				u = c.caio
			}
			w := newUndoWatch(t, c.armed)
			w.run(t, name, nil, func() {
				c.h.roller.queue(5, 5, 5)
				c.mustMoveBeam(t, u, z.GetId(), tt.col, 7, tt.edit...)
			})
			c.wantBeamAt(t, 18, false)
			if cur, _, _ := c.hp(t, "Ogro"); cur != 59 {
				t.Errorf("the ogre's hit points = %d, want 59", cur)
			}
			if c.windowOf(t, c.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) != nil {
				t.Error("Pensantus's player is still asked the save of the move that was undone")
			}
		})
	}
}

// holdSpell makes an NPC of 1 hit point hold the concentration of a spell.
func (c *cave) holdSpell(t *testing.T, label, spell string) {
	t.Helper()
	cur, _, _ := c.hp(t, label)
	if _, err := c.adjustHP(t, c.get(t, c.master), label, damageHP(cur-1)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints(%s) error = %v", label, err)
	}
	c.concentrate(t, label, spell)
}

// A move that drops the area's own caster ends the area. Its undo gives the hit points and the concentration back; the
// area stays ended, as in the undo of any damage that ended one.
func TestUndoOfAMoveThatEndedItsOwnArea(t *testing.T) {
	t.Parallel()
	c, z := nextBeam(t)
	c.holdSpell(t, "Ogro", moonbeamKey)
	if _, err := c.h.pool.Exec(t.Context(), `UPDATE spell_zones SET owner_id = $2 WHERE id = $1`, z.GetId(), c.id(t, "Ogro")); err != nil {
		t.Fatalf("give the beam to the ogre: %v", err)
	}
	c.h.roller.queue(1, 1, 1)
	c.mustMoveBeam(t, c.master, z.GetId(), 8, 7)
	if zs := zonesOf(c.get(t, c.master), moonbeamKey); len(zs) != 0 {
		t.Fatalf("zones after their caster fell = %v, want none", zs)
	}
	c.undoLast(t)
	if cur, _, _ := c.hp(t, "Ogro"); cur != 1 {
		t.Errorf("the ogre's hit points = %d, want 1", cur)
	}
	if got := byLabel(t, c.get(t, c.master), "Ogro").GetConcentrationSpell(); got != moonbeamKey {
		t.Errorf("the ogre concentrates on %q, want %q", got, moonbeamKey)
	}
}

// A move that ends one creature's concentration and then slows another leaves the second one's line in between: the undo
// gives the concentration back all the same.
func TestUndoOfAMoveOverTwoGivesAConcentrationBack(t *testing.T) {
	t.Parallel()
	c := zoneCave(t)
	c.zoneFight(t)
	c.castSpiritGuardians(t, 3)
	if _, err := c.move(t, c.master, "Goblin", 9, 7); err != nil {
		t.Fatalf("MoveCombatant(Goblin) error = %v", err)
	}
	c.holdSpell(t, "Ogro", blessKey)
	z := c.oneZone(t, c.master, spiritGuardiansKey)
	c.mustMoveBeam(t, c.master, z.GetId(), 16, 7)
	w := newUndoWatch(t, c.armed)
	w.run(t, "the aura moved over an ogre that concentrates and a goblin", nil, func() {
		c.h.roller.queue(1, 1, 1, 1, 1, 1, 1, 1)
		c.mustMoveBeam(t, c.master, z.GetId(), 8, 7)
		if cur, _, _ := c.hp(t, "Ogro"); cur != 0 {
			t.Fatalf("the ogre's hit points = %d, want 0", cur)
		}
		if cardOf(t, byLabel(t, c.get(t, c.master), "Goblin"), "effect:spirit-guardians-slowed") == nil {
			t.Fatal("the goblin is not slowed")
		}
	})
	if got := byLabel(t, c.get(t, c.master), "Ogro").GetConcentrationSpell(); got != blessKey {
		t.Errorf("the ogre concentrates on %q, want %q", got, blessKey)
	}
}

// An undo that moves no caster leaves an aura where the master put it by hand.
func TestUndoOfADamageLeavesAnAuraMovedByHandWhereItIs(t *testing.T) {
	t.Parallel()
	c := zoneCave(t)
	e := c.zoneFight(t)
	c.castSpiritGuardians(t, 3)
	c.mustMoveBeam(t, c.master, c.oneZone(t, c.master, spiritGuardiansKey).GetId(), 16, 7) // over nobody
	e = c.passTo(t, e, "Pensantus")
	hit := c.mustAttack(t, c.ana, e, "Pensantus", fireBolt, "Goblin", d20(19))
	c.h.roller.queue(1, 1)
	c.mustDamage(t, c.ana, e, hit.GetPendingDamage().GetId(), inAppDamage)
	c.undoLast(t)
	if got := c.oneZone(t, c.master, spiritGuardiansKey).GetOrigin(); got.GetCol() != 16 || got.GetRow() != 7 {
		t.Errorf("the aura stands on (%d,%d), want (16,7)", got.GetCol(), got.GetRow())
	}
}

// A retry of an undone move with the same key is not a second move.
func TestARetryAfterTheUndoOfAMoveMovesNothing(t *testing.T) {
	t.Parallel()
	c, z := nextBeam(t)
	key := newKey()
	same := func(r *playv1.MoveSpellZoneRequest) { r.IdempotencyKey = key }
	c.mustMoveBeam(t, c.caio, z.GetId(), 14, 7, same)
	c.undoLast(t)
	c.mustMoveBeam(t, c.caio, z.GetId(), 14, 7, same)
	c.wantBeamAt(t, 18, false)
}

// Cloudkill's drift comes with the turn: it is not an action of its own to take back.
func TestCloudkillsDriftIsNotUndoneByItself(t *testing.T) {
	t.Parallel()
	c := zoneCave(t)
	c.passTo(t, c.zoneFight(t), "Pensantus")
	c.mustCastArea(t, c.ana, "Pensantus", cloudkillKey, slotOfLevel(5), at(16, 7), nil)
	c.nextTurnOf(t, "Pensantus")
	if got := c.oneZone(t, c.master, cloudkillKey).GetOrigin().GetCol(); got != 18 {
		t.Fatalf("the cloud stands at column %d, want 18: it drifted", got)
	}
	c.undoLast(t) // the end of the turn, which the drift came with
	if got := c.oneZone(t, c.master, cloudkillKey).GetOrigin().GetCol(); got != 16 {
		t.Errorf("after the undo the cloud stands at column %d, want 16", got)
	}
}

// A hidden caster's zone offers nothing to a player, and its "Agir por" move gives them no hint.
func TestAHiddenCastersMoveIsOfferedToTheMasterAlone(t *testing.T) {
	t.Parallel()
	c := newCaveWith(t, 5, []string{thunderwave})
	c.druidFight(t)
	c.mustCastArea(t, c.master, "Druida", moonbeamKey, slotOfLevel(2), at(7, 7), nil)
	c.nextTurnOf(t, "Druida")
	z := c.oneZone(t, c.master, moonbeamKey)
	wantMoveSays(t, "the master", z, 60, true, unblocked)
	for _, u := range []*user{c.caio, c.ana, c.bia} {
		if zs := c.get(t, u).GetZones(); len(zs) != 0 {
			t.Errorf("a player reads the zones %v of a hidden caster", zs)
		}
	}
	player, err := c.h.svc.hub.Subscribe(c.campaignID, live.Subscriber{UserID: c.ana.id})
	if err != nil {
		t.Fatal(err)
	}
	defer player.Close()
	c.mustMoveBeam(t, c.master, z.GetId(), 8, 8, byCaster())
	if got := heard(player); got != 0 {
		t.Errorf("a player heard %d events of a hidden caster's move, want none", got)
	}
	if !byLabel(t, c.get(t, c.master), "Druida").GetActionUsed() {
		t.Error("the druid's action is not used after the move by_caster")
	}
	if leaks := zoneLeaks(t, c, c.ana, z.GetId()); len(leaks) != 0 {
		t.Errorf("another player's copy has %v of the hidden caster's move", leaks)
	}
}

// casterReads is what Toren's player reads of a move of the beam to (15,7), field by field, with the hidden
// goblin on the given square: the preview and the answer of their own call, the encounter and the log.
func casterReads(t *testing.T, goblinCol, goblinRow int32, actingFor bool) []string {
	t.Helper()
	c, z := nextBeam(t)
	c.mustMove(t, c.master, "Goblin", goblinCol, goblinRow)
	c.hide(t, "Goblin")
	w := newUndoWatch(t, c.armed)
	c.h.roller.queue(5, 5, 5)
	var lines []string
	if actingFor {
		c.mustMoveBeam(t, c.master, z.GetId(), 15, 7, byCaster())
	} else {
		preview, err := c.previewMove(t, c.caio, z.GetId(), 15, 7, false)
		if err != nil {
			t.Fatalf("PreviewSpellZoneMove() error = %v", err)
		}
		res, err := c.moveBeam(t, c.caio, z.GetId(), 15, 7)
		if err != nil {
			t.Fatalf("MoveSpellZone() error = %v", err)
		}
		answer := proto.CloneOf(res.GetEncounter())
		answer.Revision = 0
		lines = append(w.protoLines(t, "preview", preview), w.protoLines(t, "answer", answer)...)
	}
	e := c.get(t, c.caio)
	read := proto.CloneOf(e)
	read.Revision = 0
	lines = append(lines, w.protoLines(t, "combat", read)...)
	return append(lines, w.logLines("caio", c.log(t, c.caio, e))...)
}

// A creature the caster's player does not see, caught by the beam, changes nothing of what they read.
func TestTheCastersMoveTellsNothingOfAHiddenCreature(t *testing.T) {
	t.Parallel()
	for name, actingFor := range map[string]bool{"the player's move": false, "acting for the caster": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			caught, away := casterReads(t, 15, 8, actingFor), casterReads(t, 21, 8, actingFor)
			if d := undotest.Difference(unnumbered(away), unnumbered(caught)); len(d) != 0 {
				t.Errorf("with the hidden goblin under the beam the caster's player reads another thing:\n%v", d)
			}
		})
	}
}

// A creature stands on the square picked and the move takes it all the same: the beam lands on it, and the
// sphere, by its own rule, stops beside it and hits it.
func TestAMoveTakesAnOccupiedSquare(t *testing.T) {
	t.Parallel()
	t.Run("the beam", func(t *testing.T) {
		t.Parallel()
		c, z := nextBeam(t)
		c.mustMove(t, c.master, "Goblin", 15, 7)
		c.h.roller.queue(5, 5, 5)
		c.mustMoveBeam(t, c.caio, z.GetId(), 15, 7)
		c.wantBeamAt(t, 15, true)
	})
	t.Run("the sphere", func(t *testing.T) {
		t.Parallel()
		c := ramFight(t)
		c.mustMove(t, c.master, "Goblin", 11, 7)
		c.h.roller.queue(5, 2, 3)
		c.mustMoveSphere(t, c.caio, 11, 7)
		c.wantSphereAt(t, 12, 7, false, true)
	})
}

// A hidden creature on the square picked reads, for the caster's player, as an empty square. The sphere's is
// TestTheSphereMoveTellsNothingOfAHiddenCreature.
func TestAHiddenCreatureOnThePickedSquareReadsAsNone(t *testing.T) {
	t.Parallel()
	on, away := casterReads(t, 15, 7, false), casterReads(t, 21, 8, false)
	if d := undotest.Difference(unnumbered(away), unnumbered(on)); len(d) != 0 {
		t.Errorf("with the hidden goblin on the square the caster's player reads another thing:\n%v", d)
	}
}
