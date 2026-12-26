package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The loading property (SRD 5.1, "Weapons": only one piece of ammunition from it in an action, a bonus action or a
// reaction, whatever the number of attacks). These tests need the database (MEURPG_TEST_DATABASE_URL).

const lightCrossbow = "equipment:crossbow-light"

const (
	loadingBlocked = playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_WEAPON_LOADING
	loadingCode    = rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_WEAPON_LOADING
	ruleLoading    = playv1.MasterRule_MASTER_RULE_WEAPON_LOADING
)

// loading is the party with Toren a level 5 fighter (Extra Attack, Action Surge) who carries the weapons, on turn with
// the goblin at the column (he stands at column 3).
func newLoading(t *testing.T, goblinCol int32, weapons ...string) (*archery, *playv1.Encounter) {
	t.Helper()
	s := &archery{newArmedWith(t, func(a *armed) {
		scores := &rulesv1.AbilityScores{Strength: 14, Dexterity: 16, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, scores, weapons, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, scores, nil, []string{fireBolt})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, scores, []string{rapier}, nil)
	})}
	e := s.fight(t, goblinCol)
	return s, e
}

func (s *archery) mustShoot(t *testing.T, e *playv1.Encounter, keys ...string) {
	t.Helper()
	for i, key := range keys {
		if _, err := s.shoot(t, e, key); err != nil {
			t.Fatalf("attack %d with %s error = %v", i+1, key, err)
		}
	}
}

// loadingOption says whether the turn options offer the attack and, when not, why.
func (s *archery) loadingOption(t *testing.T, e *playv1.Encounter, key string) (bool, rulesv1.DisabledReasonCode) {
	t.Helper()
	o := attackOption(s.mustOptions(t, s.caio, e, "Toren"), key)
	return o.GetEnabled(), o.GetReason().GetCode()
}

func TestAWeaponWithLoadingShootsOnceInAnActionAlsoWithExtraAttack(t *testing.T) {
	t.Parallel()
	s, e := newLoading(t, 6, lightCrossbow, shortbowKey)
	s.mustShoot(t, e, lightCrossbow)
	if on, code := s.loadingOption(t, e, lightCrossbow); on || code != loadingCode {
		t.Errorf("the crossbow after its shot: enabled %t, reason %v; want off, WEAPON_LOADING", on, code)
	}
	if on, code := s.loadingOption(t, e, shortbowKey); !on {
		t.Errorf("the shortbow after the crossbow's shot: off (%v), want enabled", code)
	}
	_, err := s.shoot(t, e, lightCrossbow)
	wantBlockedBy(t, "a second shot of the action", err, loadingBlocked)
	s.mustShoot(t, e, shortbowKey)
	// The action spent its attacks: that is the reason, as for any weapon.
	_, err = s.shoot(t, e, lightCrossbow)
	wantBlockedBy(t, "the crossbow with the attacks used", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ATTACKS_USED)
	if _, code := s.loadingOption(t, e, lightCrossbow); code != rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_ATTACKS_USED {
		t.Errorf("the crossbow's reason with the attacks used = %v, want ATTACKS_USED", code)
	}
}

func TestActionSurgeLetsAWeaponWithLoadingShootOnceMore(t *testing.T) {
	t.Parallel()
	s, e := newLoading(t, 6, lightCrossbow)
	s.mustShoot(t, e, lightCrossbow)
	if _, err := s.takeActionRaw(t, s.caio, e, "Toren", actionSurge, func(*playv1.TakeActionRequest) {}); err != nil {
		t.Fatalf("Action Surge error = %v", err)
	}
	if on, code := s.loadingOption(t, e, lightCrossbow); !on {
		t.Errorf("the crossbow after Action Surge: off (%v), want enabled", code)
	}
	s.mustShoot(t, e, lightCrossbow)
	_, err := s.shoot(t, e, lightCrossbow)
	wantBlockedBy(t, "a second shot of the surged action", err, loadingBlocked)
}

func TestTheExtraActionIsAnActionOfItsOwnForAWeaponWithLoading(t *testing.T) {
	t.Parallel()
	s, e := newLoading(t, 6, lightCrossbow)
	takeActionHaste(t, s.armed, e)
	extra := func(r *playv1.RollAttackRequest) { d20(1)(r); r.UseExtraAction = true }
	s.mustAttack(t, s.caio, e, "Toren", lightCrossbow, "Goblin", extra)
	s.mustShoot(t, e, lightCrossbow) // the extra action's shot does not count against the action
	_, err := s.shoot(t, e, lightCrossbow)
	wantBlockedBy(t, "a second shot of the action", err, loadingBlocked)
}

func TestUndoingAShotGivesTheWeaponWithLoadingItsShotBack(t *testing.T) {
	t.Parallel()
	s, e := newLoading(t, 6, lightCrossbow)
	s.mustShoot(t, e, lightCrossbow)
	s.undoLast(t, e)
	if on, code := s.loadingOption(t, e, lightCrossbow); !on {
		t.Errorf("the crossbow after the undo: off (%v), want enabled", code)
	}
	s.mustShoot(t, e, lightCrossbow)
}

func TestAWeaponWithLoadingShootsAgainOnTheNextTurn(t *testing.T) {
	t.Parallel()
	s, e := newLoading(t, 6, lightCrossbow)
	s.mustShoot(t, e, lightCrossbow)
	for range 4 {
		s.mustEndTurn(t, s.master, e)
	}
	s.mustShoot(t, e, lightCrossbow)
}

func TestThrownAndImprovisedAttacksHaveNoLoadingLimit(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		goblinCol int32
		key       string
	}{
		"thrown dagger":             {goblinCol: 6, key: "equipment:dagger"},
		"a crossbow used as a club": {goblinCol: 4, key: lightCrossbow + ":melee"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, e := newLoading(t, tc.goblinCol, lightCrossbow, "equipment:dagger")
			s.mustShoot(t, e, tc.key, tc.key)
		})
	}
}

func TestTheMasterIsWarnedOfASecondShotOfAWeaponWithLoadingAndMayGoPast(t *testing.T) {
	t.Parallel()
	s, e := newLoading(t, 6, lightCrossbow)
	s.mustShoot(t, e, lightCrossbow)
	s.statesEconomy(t, e, "Toren", ruleLoading, s.economyAttack(t, e, "Toren", lightCrossbow, "Goblin", false))
}
