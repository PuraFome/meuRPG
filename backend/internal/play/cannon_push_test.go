package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The push or the pull a table creature's own attack offers its owner on a hit (#874). The names are invented; these
// tests need the database. The cannon stands below the goblin and its owner to the goblin's right, so that a push
// from the cannon and one from the owner give different squares.

const (
	pushCannonCol, pushCannonRow = 4, 6
	goblinCol, goblinRow         = 4, 3
)

// pushingCannon is cannonEntry with the shot carrying a hit_rider of the move, edited by edit.
func pushingCannon(move string, ft int32, edit ...func(*rulesv1.TableEffect)) *rulesv1.TableCreature {
	e := cannonEntry()
	rider := &rulesv1.TableEffect{Type: "hit_rider", ForcedMove: move, ForcedMoveFt: ft}
	for _, f := range edit {
		f(rider)
	}
	e.Attacks[0].HitRider = rider
	return e
}

// savedPush makes the rider ask a Strength save.
func savedPush(r *rulesv1.TableEffect) { r.SaveAbility, r.Ability = "str", "str" }

// newPushed is a fight with the cannon of the entry summoned before it, on the owner's turn, with the cannon below the
// goblin. With theatre there is no map. with may change the plan before it starts.
func newPushed(t *testing.T, entry *rulesv1.TableCreature, theatre bool, with ...func(*cannoneers, *plan)) *ordered {
	t.Helper()
	f := newCannoneersOf(t, entry)
	f.summonBefore(t)
	p := f.cannonPlan(theatre)
	for _, w := range with {
		w(f, &p)
	}
	c := &ordered{cannoneers: f, e: f.start(t, p)}
	if !theatre {
		f.putCannon(t, pushCannonCol, pushCannonRow)
	}
	return c
}

// hitGoblin is the owner's order to shoot the goblin with its damage, applied.
func (c *ordered) hitGoblin(t *testing.T) {
	t.Helper()
	pd := c.mustShoot(t).GetPendingDamage()
	if pd == nil {
		t.Fatal("the shot missed")
	}
	got := c.mustDamage(t, c.ana, c.get(t, c.master), pd.GetId(), typedDamage(1)).GetPendingDamage()
	if got.GetStatus() == playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_ROLLED {
		if _, err := c.settle(t, c.master, c.get(t, c.master), got.GetId(), true); err != nil {
			t.Fatalf("apply the damage: %v", err)
		}
	}
}

func (c *ordered) goblinAt(t *testing.T) [2]int32 {
	t.Helper()
	return c.squareOfLabel(t, "Goblin")
}

// pushOffer is the only feature offer the owner reads, which names the cannon as the attacker.
func (c *ordered) pushOffer(t *testing.T) *playv1.HitRiderOffer {
	t.Helper()
	offer := c.oneFeatureOffer(t, c.ana)
	if got := c.cannonOf(t, c.master).GetId(); offer.GetAttackerId() != got {
		t.Errorf("attacker = %s, want the cannon %s", offer.GetAttackerId(), got)
	}
	return offer
}

// answer is the answer of the owner's offer by u.
func (c *ordered) answer(t *testing.T, u *user, id string, choice playv1.HitRiderChoice, ft *int32) error {
	t.Helper()
	_, err := c.useFeature(t, u, c.get(t, c.master), id, choice, ft)
	return err
}

// The owner is offered the push and applies it: the goblin goes away from the cannon's square, not from the owner's.
func TestCannonHitOffersItsPushToTheOwner(t *testing.T) {
	t.Parallel()
	c := newPushed(t, pushingCannon(rules.ForcedMovePush, 10), false)
	c.hitGoblin(t)
	offer := c.pushOffer(t)
	if offer.GetActionNamePt() != "Empurrão" || offer.GetMaxFt() != 10 {
		t.Errorf("offer = %v, want the push of 10 ft", offer)
	}
	if err := c.answer(t, c.ana, offer.GetId(), featurePush, nil); err != nil {
		t.Fatalf("UseHitRider(owner) error = %v", err)
	}
	if got := c.goblinAt(t); got != [2]int32{goblinCol, goblinRow - 2} {
		t.Errorf("the Goblin stands at %v, want (%d, %d): 10 ft away from the cannon", got, goblinCol, goblinRow-2)
	}
	line := c.lastRiderLine(t)
	if line.GetPushedFt() != 10 || line.GetSourceNamePt() != "Empurrão" {
		t.Errorf("the line = %v, want 10 ft of Empurrão", line)
	}
}
