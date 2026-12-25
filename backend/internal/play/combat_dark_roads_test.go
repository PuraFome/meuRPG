package play

import (
	"testing"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The other roads of an attack read the dark as the attack on the attacker's turn does.

// A Fog Cloud counts both ways, on a map with fog and on one without: the two inside it do not see each other.
func TestUnseen_AFogCloudCountsBothWaysOnBothKindsOfMap(t *testing.T) {
	t.Parallel()
	both := darkRead{darkNormal, []playv1.AdvantageSourceKind{unseenAttacker, unseenTarget}}
	nothing := darkRead{mode: darkNormal}
	for name, tc := range map[string]struct {
		fog               bool
		origin            int32
		master, hero, npc darkRead
	}{
		"a map without fog":      {false, 7, both, darkRead{darkNormal, []playv1.AdvantageSourceKind{unseenTarget, otherSource}}, both},
		"a fog map":              {true, 7, both, darkRead{darkNormal, []playv1.AdvantageSourceKind{unseenTarget, otherSource}}, both},
		"a fog map, cloud away":  {true, 20, nothing, nothing, nothing},
		"no fog, the cloud away": {false, 20, nothing, nothing, nothing},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := obscureCave(t)
			if tc.fog {
				f := newFogCaveWith(t, c)
				f.paint(t, mapsv1.MapLayer_MAP_LAYER_LIGHT, int32(grid.Bright), &mapsv1.MapSquare{Col: 6, Row: 7}, &mapsv1.MapSquare{Col: 7, Row: 7})
			}
			e := c.start(t, plan{
				npcs:     []*playv1.Participant{{CharacterId: c.bestiaryNPC(t, "monster:bandit", "Vigia").GetId()}},
				npcRolls: []int{2},
				players:  map[string]int32{"Pensantus": 20, "Toren": 15, "Brisa": 1},
				reveal:   []string{"Vigia"},
				at:       map[string][2]int32{"Toren": {6, 7}, "Pensantus": {12, 7}, "Brisa": {3, 8}, "Vigia": {7, 7}},
			})
			c.mustCastArea(t, c.ana, "Pensantus", fogCloudKey, slotOfLevel(1), at(tc.origin, 7), nil)
			e = c.passTo(t, e, "Toren")
			// A player who does not see the creature on the fog map has no target to read; the master reads it for him.
			tg, _ := c.firstTarget(t, c.master, e, "Toren", "Vigia")
			wantSources(t, "the master", tg.GetRollMode(), tg.GetSources(), tc.master)
			if !tc.fog || tc.origin != 7 {
				c.wantOptionsAndRoll(t, c.caio, e, "Toren", "Vigia", tc.hero)
			}
			c.wantOptionsAndRoll(t, c.master, e, "Vigia", "Toren", tc.npc)
		})
	}
}

func TestUnseen_AnOpportunityAttackInTheDarkHasTheAdvantageOfOneThatIsNotSeen(t *testing.T) {
	t.Parallel()
	c, e := darkFight(t, false)
	c.passTo(t, e, "Toren")
	c.walkAway(t)
	c.wantOffered(t, "in the dark", "Orc")
	offer := c.offersOf(t, c.master)[0]
	res := c.mustAttack(t, c.master, e, "Orc", offer.GetAttacks()[0].GetKey(), "Toren", func(r *playv1.RollAttackRequest) {
		inAppRoll(r)
		r.OpportunityOfferId = offer.GetId()
	})
	wantSources(t, "the opportunity attack", res.GetRoll().GetMode(), res.GetRoll().GetSources(), darkRead{darkAdv, []playv1.AdvantageSourceKind{unseenAttacker}})
}

func TestUnseen_AReadiedAttackInTheDarkHasTheAdvantageOfOneThatIsNotSeen(t *testing.T) {
	t.Parallel()
	c, e := darkFight(t, false)
	e = c.passTo(t, e, "Orc")
	_, key := c.firstTarget(t, c.master, e, "Orc", "Toren")
	c.mustReady(t, c.master, &playv1.ReadyActionRequest{
		CampaignId: c.campaignID, EncounterId: e.GetId(), CombatantId: c.id(t, "Orc"), IdempotencyKey: newKey(),
		TriggerText: readyTrigger, Kind: playv1.ReadiedKind_READIED_KIND_ATTACK, ActionKey: key, TargetCombatantId: c.id(t, "Toren"),
	})
	e = c.mustEndTurn(t, c.master, e)
	w := c.mustFire(t, e, "Orc")
	res := c.mustAttack(t, c.master, e, "Orc", key, "Toren", func(r *playv1.RollAttackRequest) {
		inAppRoll(r)
		r.CatchWindowId = w.GetId()
	})
	wantSources(t, "the readied attack", res.GetRoll().GetMode(), res.GetRoll().GetSources(), darkRead{darkAdv, []playv1.AdvantageSourceKind{unseenAttacker}})
}

// The master's own mode wins over what the dark gives.
func TestUnseen_TheMastersOwnModeWinsOverTheDark(t *testing.T) {
	t.Parallel()
	c, e := darkFight(t, false)
	e = c.passTo(t, e, "Orc")
	tg, key := c.firstTarget(t, c.master, e, "Orc", "Toren")
	if tg.GetRollMode() != darkAdv {
		t.Fatalf("the suggestion is %v, want advantage", tg.GetRollMode())
	}
	res := c.mustAttack(t, c.master, e, "Orc", key, "Toren", func(r *playv1.RollAttackRequest) {
		inAppRoll(r)
		r.RollMode, r.ModeReason = darkDis, "o mestre decidiu"
	})
	if res.GetRoll().GetMode() != darkDis {
		t.Errorf("the roll's mode = %v, want the master's disadvantage", res.GetRoll().GetMode())
	}
}
