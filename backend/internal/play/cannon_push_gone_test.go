package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/undotest"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// A creature that is gone, and a target that is, offer nothing, and what stops a push names nobody to the owner (#874).

// shotHit is the owner's hit whose damage is still to be rolled.
func (c *ordered) shotHit(t *testing.T) string {
	t.Helper()
	pd := c.mustShoot(t).GetPendingDamage()
	if pd == nil {
		t.Fatal("the shot missed")
	}
	return pd.GetId()
}

func (c *ordered) sendAway(t *testing.T) {
	t.Helper()
	var id string
	if err := c.h.pool.QueryRow(t.Context(), `SELECT creature_id FROM combatants WHERE id = $1`, c.cannonOf(t, c.master).GetId()).Scan(&id); err != nil {
		t.Fatalf("read the creature: %v", err)
	}
	c.dismissCreatureAs(t, c.ana, id)
}

func (c *ordered) defeat(t *testing.T) {
	t.Helper()
	if _, err := c.adjustHP(t, c.get(t, c.master), "Canhão", damageHP(500)); err != nil {
		t.Fatalf("defeat the cannon: %v", err)
	}
}

// noOffer fails when the master or the owner reads an offer.
func (c *ordered) noOffer(t *testing.T, when string) {
	t.Helper()
	for who, u := range map[string]*user{"the master": c.master, "the owner": c.ana} {
		if got := c.featureOffers(t, u); len(got) != 0 {
			t.Errorf("%s: %s reads the offers %v, want none", when, who, got)
		}
	}
}

// A cannon at 0 hit points or sent away offers nothing: neither when it goes before the damage lands nor, with an offer
// open, after. An answer to an open one is refused. A target at 0 is offered nothing. An offer open when the owner dies
// on their own turn is over, as the turn passes.
func TestCannonPushOfACreatureThatIsGone(t *testing.T) {
	t.Parallel()
	gone := map[string]func(t *testing.T, c *ordered){
		"at 0 hit points": func(t *testing.T, c *ordered) { t.Helper(); c.defeat(t) },
		"sent away":       func(t *testing.T, c *ordered) { t.Helper(); c.sendAway(t) },
	}
	for name, leave := range gone {
		t.Run(name+" with the offer open", func(t *testing.T) {
			t.Parallel()
			c := newPushed(t, pushingCannon(rules.ForcedMovePush, 10), false)
			c.hitGoblin(t)
			id := c.pushOffer(t).GetId()
			leave(t, c)
			c.noOffer(t, name)
			wantRiderOver(t, name, c.answer(t, c.master, id, featurePush, nil))
			if got := c.goblinAt(t); got != [2]int32{goblinCol, goblinRow} {
				t.Errorf("the Goblin stands at %v", got)
			}
		})
	}
	t.Run("its owner dies on their own turn and the turn passes", func(t *testing.T) {
		t.Parallel()
		c := newPushed(t, pushingCannon(rules.ForcedMovePush, 10), false)
		c.hitGoblin(t)
		id := c.pushOffer(t).GetId()
		turn := c.get(t, c.master).GetCurrentCombatantId()
		c.killOwner(t)
		if got := c.get(t, c.master).GetCurrentCombatantId(); got == turn {
			t.Fatalf("the turn is still of %s", got)
		}
		c.noOffer(t, "after the turn passed")
		wantRiderOver(t, "after the turn passed", c.answer(t, c.master, id, featurePush, nil))
	})
	t.Run("at 0 hit points before the damage", func(t *testing.T) {
		t.Parallel()
		c := newPushed(t, pushingCannon(rules.ForcedMovePush, 10), false)
		pending := c.shotHit(t)
		c.defeat(t)
		c.landOne(t, pending, 1)
		c.noOffer(t, "at 0 hit points")
	})
	t.Run("sent away before the damage", func(t *testing.T) {
		t.Parallel()
		c := newPushed(t, pushingCannon(rules.ForcedMovePush, 10), false)
		pending := c.shotHit(t)
		c.sendAway(t)
		_, err := c.ana.combat.RollDamage(t.Context(), connect.NewRequest(&playv1.RollDamageRequest{
			CampaignId: c.campaignID, EncounterId: c.get(t, c.master).GetId(), PendingDamageId: pending, IdempotencyKey: newKey(),
			Roll: &playv1.RollDamageRequest_RollInApp{RollInApp: true},
		}))
		if connect.CodeOf(err) != connect.CodeNotFound {
			t.Errorf("RollDamage() of a creature sent away error = %v, want not_found", err)
		}
		c.noOffer(t, "sent away")
	})
	t.Run("a target at 0", func(t *testing.T) {
		t.Parallel()
		c := newPushed(t, pushingCannon(rules.ForcedMovePush, 10), false)
		hp := byLabel(t, c.get(t, c.master), "Goblin").GetHitPointsCurrent()
		if _, err := c.adjustHP(t, c.get(t, c.master), "Goblin", damageHP(hp-1)); err != nil {
			t.Fatalf("hurt the goblin: %v", err)
		}
		c.hitGoblin(t)
		if g := byLabel(t, c.get(t, c.master), "Goblin"); !g.GetDefeated() {
			t.Fatalf("the Goblin is not down: %v", g)
		}
		c.noOffer(t, "a target at 0")
	})
}

// pushReading is what the owner reads after the push of a goblin with the hidden captain on capitaoAt and, with wall, a
// wall on the square 5 ft above the goblin.
func pushReading(t *testing.T, capitaoAt [2]int32, wall bool) (offer, after []string, goblin [2]int32) {
	t.Helper()
	f := newCannoneersOf(t, pushingCannon(rules.ForcedMovePush, 10))
	msvc, server := f.h.mapsService(t)
	maps := &fogCave{cave: &cave{armed: f.armed}, msvc: msvc, server: server}
	if wall {
		maps.paint(t, mapsv1.MapLayer_MAP_LAYER_WALL, 1, &mapsv1.MapSquare{Col: goblinCol, Row: goblinRow - 2})
	}
	f.summonBefore(t)
	p := f.cannonPlan(false)
	p.npcs = append(p.npcs, &playv1.Participant{CharacterId: f.capitao.GetId()})
	p.npcRolls = []int{2, 1}
	p.at["Capitão Goblin"] = capitaoAt
	c := &ordered{cannoneers: f, e: f.start(t, p)}
	f.putCannon(t, pushCannonCol, pushCannonRow)
	c.hitGoblin(t)
	read := func(section string) []string {
		t.Helper()
		names := undotest.NewNames()
		enc := f.get(t, f.ana)
		return slices.Concat(readingLines(t, names, section+"combat", enc), readingLines(t, names, section+"log", f.log(t, f.ana, f.get(t, f.master))))
	}
	offer = read("offered ")
	if err := c.answer(t, c.ana, c.pushOffer(t).GetId(), featurePush, nil); err != nil {
		t.Fatalf("UseHitRider() error = %v", err)
	}
	return offer, read("after "), c.goblinAt(t)
}

// A wall, or a creature the players do not see, stops the push 5 ft short, and the owner reads the same of the hidden
// creature as of a wall and, but for the stop itself, as of nobody there.
func TestCannonPushAgainstAWallOrAHiddenCreature(t *testing.T) {
	t.Parallel()
	away, behind := [2]int32{13, 8}, [2]int32{goblinCol, goblinRow - 2}
	openOffer, open, openAt := pushReading(t, away, false)
	hiddenOffer, hidden, hiddenAt := pushReading(t, behind, false)
	walledOffer, walled, walledAt := pushReading(t, away, true)
	if openAt != behind || hiddenAt != [2]int32{goblinCol, goblinRow - 1} || walledAt != hiddenAt {
		t.Fatalf("the Goblin ends at %v, %v and %v", openAt, hiddenAt, walledAt)
	}
	for _, line := range slices.Concat(hiddenOffer, hidden) {
		if strings.Contains(line, "Capitão") {
			t.Errorf("the owner reads the hidden creature: %s", line)
		}
	}
	for name, pair := range map[string][2][]string{"the offer": {openOffer, hiddenOffer}, "the offer against a wall": {walledOffer, hiddenOffer}, "a wall": {walled, hidden}} {
		if !slices.Equal(pair[0], pair[1]) {
			t.Errorf("%s: the owner reads the hidden creature unlike it:\n%s", name, strings.Join(undotest.Difference(pair[0], pair[1]), "\n"))
		}
	}
	// What the stop itself changes: the goblin's row, the feet moved and that it was cut.
	stop := []string{".row=", ".pushedFt=", ".pushStopped="}
	for _, line := range undotest.Difference(open, hidden) {
		if !slices.ContainsFunc(stop, func(s string) bool { return strings.Contains(line, s) }) {
			t.Errorf("the hidden creature changes more than the stop: %s", line)
		}
	}
}
