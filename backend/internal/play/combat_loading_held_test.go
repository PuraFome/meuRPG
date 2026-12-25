package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A shot held for a reaction window is no shot until it is rolled (loading, SRD 5.1, "Weapons"). The table rule that asks
// for enemy reactions always holds every attack of a player's character on an enemy for the master's check.
// These tests need the database (MEURPG_TEST_DATABASE_URL).

// heldShot is Toren's shot at the goblin by u, held for the master's check and not rolled yet.
func (s *archery) heldShot(t *testing.T, u *user, e *playv1.Encounter, edit func(*playv1.RollAttackRequest)) {
	t.Helper()
	res, err := s.attack(t, u, e, "Toren", lightCrossbow, "Goblin", edit)
	if err != nil || !res.GetRoll().GetHeldForReaction() {
		t.Fatalf("the shot = %v, %v; want it held", res.GetRoll(), err)
	}
}

// passChecks answers "nothing to react with" to every master's check, so the held action goes on.
func (s *archery) passChecks(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	for {
		w := s.windowOf(t, s.master, playv1.ReactionKind_REACTION_KIND_MASTER_CHECK)
		if w == nil {
			return
		}
		s.mustAnswer(t, s.master, e, w.GetId(), passAnswer)
	}
}

func (s *archery) holds(t *testing.T, state string) int {
	t.Helper()
	return s.countOf(t, `SELECT count(*) FROM reaction_holds WHERE state = $1`, state)
}

func newHeldLoading(t *testing.T) (*archery, *playv1.Encounter) {
	t.Helper()
	s, e := newLoading(t, 6, lightCrossbow)
	s.setRules(t, enemyReactionsAlways)
	return s, e
}

func TestAHeldShotOfAWeaponWithLoadingIsRolledAfterTheAnswer(t *testing.T) {
	t.Parallel()
	for name, byMaster := range map[string]bool{"the player's": false, "the master's": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, e := newHeldLoading(t)
			u := s.caio
			if byMaster {
				u = s.master
			}
			s.heldShot(t, u, e, d20(1))
			s.passChecks(t, e)
			if dropped, released := s.holds(t, "dropped"), s.holds(t, "released"); dropped != 0 || released != 1 {
				t.Fatalf("holds dropped %d, released %d; want the shot rolled", dropped, released)
			}
			_, err := s.shoot(t, e, lightCrossbow)
			wantBlockedBy(t, "a second shot of the action", err, loadingBlocked)
			s.undoLast(t, e)
			if on, code := s.loadingOption(t, e, lightCrossbow); !on {
				t.Errorf("the crossbow after the undo of the shot: off (%v), want enabled", code)
			}
		})
	}
}

func TestADroppedHeldShotLeavesTheWeaponWithLoadingItsShot(t *testing.T) {
	t.Parallel()
	s, e := newHeldLoading(t)
	s.heldShot(t, s.caio, e, d20(1))
	if _, err := s.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
		CampaignId: s.campaignID, EncounterId: e.GetId(), CombatantId: s.id(t, "Goblin"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveCombatant(Goblin) error = %v", err)
	}
	s.passChecks(t, e)
	if dropped := s.holds(t, "dropped"); dropped != 1 {
		t.Fatalf("%d dropped hold(s), want one", dropped)
	}
	if on, code := s.loadingOption(t, e, lightCrossbow); !on {
		t.Errorf("the crossbow after the dropped shot: off (%v), want enabled", code)
	}
	s.mustAttack(t, s.caio, e, "Toren", lightCrossbow, "Brisa", d20(1))
}

func TestAHeldShotOfTheExtraActionDoesNotUseTheShotOfTheAction(t *testing.T) {
	t.Parallel()
	s, e := newHeldLoading(t)
	takeActionHaste(t, s.armed, e)
	s.heldShot(t, s.caio, e, func(r *playv1.RollAttackRequest) { d20(1)(r); r.UseExtraAction = true })
	s.passChecks(t, e)
	s.heldShot(t, s.caio, e, d20(1))
	s.passChecks(t, e)
	_, err := s.shoot(t, e, lightCrossbow)
	wantBlockedBy(t, "a second shot of the action", err, loadingBlocked)
}
