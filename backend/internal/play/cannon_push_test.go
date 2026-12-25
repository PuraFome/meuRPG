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
	c.landOne(t, pd.GetId(), 1)
}

// landOne rolls a damage die of dice for a hit of the cannon and applies it when the roll left it waiting.
func (c *ordered) landOne(t *testing.T, pendingID string, dice int32) {
	t.Helper()
	got := c.mustDamage(t, c.ana, c.get(t, c.master), pendingID, typedDamage(dice)).GetPendingDamage()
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

// The master reads the offer and may answer it for the owner; another player reads none and is answered as for an offer
// that does not exist.
func TestCannonPushIsTheOwnersAndTheMastersAlone(t *testing.T) {
	t.Parallel()
	c := newPushed(t, pushingCannon(rules.ForcedMovePush, 10), false)
	c.hitGoblin(t)
	id := c.pushOffer(t).GetId()
	if got := c.oneFeatureOffer(t, c.master).GetId(); got != id {
		t.Errorf("the master reads offer %s, want %s", got, id)
	}
	if got := c.featureOffers(t, c.bia); len(got) != 0 {
		t.Errorf("another player reads the offers %v, want none", got)
	}
	theirs := c.answer(t, c.bia, id, featurePush, nil)
	bogus := c.answer(t, c.bia, newKey(), featurePush, nil)
	wantRiderOver(t, "another player's answer", theirs)
	if theirs == nil || bogus == nil || theirs.Error() != bogus.Error() {
		t.Errorf("refusals differ: %v and %v", theirs, bogus)
	}
	if err := c.answer(t, c.master, id, featurePush, nil); err != nil {
		t.Fatalf("UseHitRider(master) error = %v", err)
	}
	if got := c.goblinAt(t); got != [2]int32{goblinCol, goblinRow - 2} {
		t.Errorf("the Goblin stands at %v after the master's answer", got)
	}
}

// "Dispensar" moves nothing; the end of the owner's turn closes the offer too.
func TestCannonPushIsAnOfferNeverAutomatic(t *testing.T) {
	t.Parallel()
	for name, closeIt := range map[string]func(t *testing.T, c *ordered, id string){
		"declined": func(t *testing.T, c *ordered, id string) {
			t.Helper()
			if err := c.answer(t, c.ana, id, featureDecline, nil); err != nil {
				t.Fatalf("decline: %v", err)
			}
		},
		"the owner's turn ended": func(t *testing.T, c *ordered, _ string) {
			t.Helper()
			c.mustEndTurn(t, c.ana, c.get(t, c.master))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newPushed(t, pushingCannon(rules.ForcedMovePush, 10), false)
			c.hitGoblin(t)
			id := c.pushOffer(t).GetId()
			if got := c.goblinAt(t); got != [2]int32{goblinCol, goblinRow} {
				t.Errorf("the Goblin stands at %v before any answer", got)
			}
			closeIt(t, c, id)
			if got := c.featureOffers(t, c.master); len(got) != 0 {
				t.Errorf("offers = %v, want none", got)
			}
			wantRiderOver(t, "a late answer", c.answer(t, c.ana, id, featurePush, nil))
			if got := c.goblinAt(t); got != [2]int32{goblinCol, goblinRow} {
				t.Errorf("the Goblin stands at %v, want it where it was", got)
			}
		})
	}
}

// A pull brings the goblin toward the cannon; a save failed moves it and a save passed does not, against the creature's
// own DC.
func TestCannonPullAndSave(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		entry  *rulesv1.TableCreature
		choice playv1.HitRiderChoice
		faces  []int
		row    int32
		result playv1.HitRiderLogResult
	}{
		"a pull": {
			entry: pushingCannon(rules.ForcedMovePull, 5), choice: featurePull, row: goblinRow + 1,
			result: playv1.HitRiderLogResult_HIT_RIDER_LOG_RESULT_APPLIED,
		},
		"a failed save": {
			entry: pushingCannon(rules.ForcedMovePush, 10, savedPush), choice: featurePush, faces: []int{1}, row: goblinRow - 2,
			result: playv1.HitRiderLogResult_HIT_RIDER_LOG_RESULT_FAILED,
		},
		"a passed save": {
			entry: pushingCannon(rules.ForcedMovePush, 10, savedPush), choice: featurePush, faces: []int{20}, row: goblinRow,
			result: playv1.HitRiderLogResult_HIT_RIDER_LOG_RESULT_SAVED,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newPushed(t, tc.entry, false)
			c.hitGoblin(t)
			offer := c.pushOffer(t)
			if tc.faces != nil {
				c.h.roller.queue(tc.faces...)
			}
			if err := c.answer(t, c.ana, offer.GetId(), tc.choice, nil); err != nil {
				t.Fatalf("UseHitRider() error = %v", err)
			}
			if got := c.goblinAt(t); got != [2]int32{goblinCol, tc.row} {
				t.Errorf("the Goblin stands at %v, want (%d, %d)", got, goblinCol, tc.row)
			}
			c.wantSaveLine(t, tc.result, tc.faces != nil)
		})
	}
}

// wantSaveLine checks the master's line of the answer; with a save its DC is 8 + the animated armor's proficiency (+2)
// + its Strength 14 (+2).
func (c *ordered) wantSaveLine(t *testing.T, result playv1.HitRiderLogResult, saved bool) {
	t.Helper()
	line := c.lastRiderLine(t)
	if line.GetResult() != result {
		t.Errorf("result = %v, want %v", line.GetResult(), result)
	}
	if saved && line.GetDc() != 12 {
		t.Errorf("DC = %d, want 12", line.GetDc())
	}
}

// With no map the offer opens and is answered, and the move is left to the table.
func TestCannonPushWithNoMap(t *testing.T) {
	t.Parallel()
	c := newPushed(t, pushingCannon(rules.ForcedMovePush, 10), true)
	c.hitGoblin(t)
	if err := c.answer(t, c.ana, c.pushOffer(t).GetId(), featurePush, nil); err != nil {
		t.Fatalf("UseHitRider() error = %v", err)
	}
	line := c.lastRiderLine(t)
	if !line.GetPushNoMap() || line.GetPushedFt() != 0 {
		t.Errorf("line = %v, want the move left to the table", line)
	}
	if g := byLabel(t, c.get(t, c.master), "Goblin"); g.GetCol() != 0 || g.GetRow() != 0 {
		t.Errorf("the Goblin has a square: %v", g)
	}
}

// With no map a push of a hit leaves who stands beside whom as it was (RN-25).
func TestCannonPushWithNoMapKeepsThePairs(t *testing.T) {
	t.Parallel()
	c := newPushed(t, pushingCannon(rules.ForcedMovePush, 10), true)
	c.hitGoblin(t)
	id := c.pushOffer(t).GetId()
	c.mustBeside(t, c.e, "Goblin", "Canhão", cannonOwner)
	pairs := c.besideOf(t, c.master, "Goblin")
	if len(pairs) != 2 {
		t.Fatalf("beside the Goblin = %v, want the two listed", pairs)
	}
	if err := c.answer(t, c.ana, id, featurePush, nil); err != nil {
		t.Fatalf("UseHitRider() error = %v", err)
	}
	c.wantBeside(t, "after the push", map[string][]string{"Goblin": pairs})
}

// orderAgain gives the owner and the cannon back what the command spent, so that the cannon hits twice in one turn.
func (c *ordered) orderAgain(t *testing.T) {
	t.Helper()
	c.execSQL(t, `UPDATE combatants SET bonus_action_used = false WHERE id = $1`, c.id(t, cannonOwner))
	c.execSQL(t, `UPDATE combatants SET commanded = false, action_used = false, attacks_made = 0 WHERE id = $1`, c.cannonOf(t, c.master).GetId())
}

// A push is offered once a turn by default, spent when it is applied and not when it is declined; one of each hit is
// offered on every hit.
func TestCannonPushFrequency(t *testing.T) {
	t.Parallel()
	eachHit := func(r *rulesv1.TableEffect) { r.Frequency = rules.ExtraDamageEachHit }
	for name, tc := range map[string]struct {
		entry *rulesv1.TableCreature
		first playv1.HitRiderChoice
		want  int
	}{
		"once a turn, applied":  {pushingCannon(rules.ForcedMovePush, 5), featurePush, 0},
		"once a turn, declined": {pushingCannon(rules.ForcedMovePush, 5), featureDecline, 1},
		"each hit, applied":     {pushingCannon(rules.ForcedMovePush, 5, eachHit), featurePush, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newPushed(t, tc.entry, false)
			c.hitGoblin(t)
			if err := c.answer(t, c.ana, c.pushOffer(t).GetId(), tc.first, nil); err != nil {
				t.Fatalf("UseHitRider() error = %v", err)
			}
			c.orderAgain(t)
			c.hitGoblin(t)
			if got := c.featureOffers(t, c.ana); len(got) != tc.want {
				t.Errorf("offers of the second hit = %v, want %d", got, tc.want)
			}
		})
	}
}

// The cannon's own attack with the push opens no creature's card and no reminder, and an attack of the base stat block
// with a save on a hit still opens the master's alone, with no feature's offer.
func TestCannonPushAndTheStatBlocksRidersNeverBoth(t *testing.T) {
	t.Parallel()
	entry := pushingCannon(rules.ForcedMovePush, 10)
	entry.BaseKey = "monster:wolf"
	c := newPushed(t, entry, false)
	c.hitGoblin(t)
	offers := c.get(t, c.master).GetHitRiders()
	if len(offers) != 1 || offers[0].GetKind() != playv1.HitRiderKind_HIT_RIDER_KIND_FEATURE {
		t.Fatalf("offers of the shot = %v, want the push alone", offers)
	}

	d := newPushed(t, entry, false)
	d.putCannon(t, goblinCol, goblinRow+1)
	res, err := d.shoot(t, d.ana, d.cannonKey+"#bite")
	if err != nil {
		t.Fatalf("bite: %v", err)
	}
	d.landOne(t, res.GetPendingDamage().GetId(), 2)
	offers = d.get(t, d.master).GetHitRiders()
	if len(offers) != 1 || offers[0].GetKind() != playv1.HitRiderKind_HIT_RIDER_KIND_CREATURE {
		t.Fatalf("offers of the bite = %v, want the stat block's alone", offers)
	}
	if got := d.get(t, d.ana).GetHitRiders(); len(got) != 0 {
		t.Errorf("the owner reads the bite's offers %v, want none", got)
	}
}

// The undo of the answer puts the goblin back and opens the offer; the undo of the hit's damage then takes it away.
func TestCannonPushUndo(t *testing.T) {
	t.Parallel()
	for name, choice := range map[string]playv1.HitRiderChoice{"applied": featurePush, "declined": featureDecline} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newPushed(t, pushingCannon(rules.ForcedMovePush, 10), false)
			w := newUndoWatch(t, c.armed)
			c.hitGoblin(t)
			id := c.pushOffer(t).GetId()
			w.run(t, "the answer", nil, func() {
				if err := c.answer(t, c.ana, id, choice, nil); err != nil {
					t.Fatalf("UseHitRider() error = %v", err)
				}
			})
			if got := c.goblinAt(t); got != [2]int32{goblinCol, goblinRow} {
				t.Errorf("the Goblin stands at %v after the undo", got)
			}
			if got := c.pushOffer(t).GetId(); got != id {
				t.Errorf("offer = %s, want %s open again", got, id)
			}
			c.mustUndo(t, c.get(t, c.master))
			if got := c.featureOffers(t, c.master); len(got) != 0 {
				t.Errorf("offers after the hit's undo = %v, want none", got)
			}
		})
	}
}
