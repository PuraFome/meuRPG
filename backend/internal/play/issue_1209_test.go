package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// #1209: the master's grapple past the size limit is warned. These tests need the database (MEURPG_TEST_DATABASE_URL).

// sizeFight is the cave with Goblin 1 (Small) on turn next to the ogre (Large).
func sizeFight(t *testing.T) *cx {
	t.Helper()
	c := newCave(t)
	e := c.passTo(t, c.fight(t), "Goblin 1")
	c.aim(t, map[string][2]int32{"Ogro": {19, 5}})
	return &cx{armed: c.armed, e: e}
}

func TestIssue1209_AGrapplePastTheSizeIsWarned(t *testing.T) {
	t.Parallel()
	x := sizeFight(t)
	x.wantWarnedUnspent(t, "Goblin 1", "a goblin grappling an ogre", func() error {
		_, err := x.grapple(t, x.master, "Goblin 1", "Ogro", 10)
		return err
	})
}

func TestIssue1209_TheMastersTargetListMarksTheOgreTooBig(t *testing.T) {
	t.Parallel()
	x := sizeFight(t)
	ogre := x.id(t, "Ogro")
	opts := x.mustOptions(t, x.master, x.e, "Goblin 1")
	for _, tg := range grappleOption(opts, playv1.ContestAttackOptionKind_CONTEST_ATTACK_OPTION_KIND_GRAPPLE).GetTargets() {
		if tg.GetCombatantId() != ogre {
			continue
		}
		if tg.GetEligible() || tg.GetReason() != playv1.ContestTargetReason_CONTEST_TARGET_REASON_TOO_BIG {
			t.Errorf("the master's ogre = %v, want not eligible: too big", tg)
		}
		return
	}
	t.Fatal("the master's grapple list has no ogre")
}

func TestIssue1209_AGrappleThatCameFromAnAttackGoesWithNoWarning(t *testing.T) {
	t.Parallel()
	x := sizeFight(t)
	x.mustStart(t, x.master, func(r *playv1.StartContestRequest) {
		r.InitiatorId, r.TargetId, r.Purpose = x.id(t, "Goblin 1"), x.id(t, "Ogro"), playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE
		r.Kind, r.EscapeDc, r.Roll = kindEscapeDC, 12, nil
	})
}

func TestIssue1209_AGoblinGrapplingAMediumBanditGoesWithNoWarning(t *testing.T) {
	t.Parallel()
	x := sizeFight(t)
	x.h.roller.queue(1)
	x.mustAddMonsters(t, x.e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Name, r.Hidden = bandit, 1, "Salteador", new(false)
	})
	x.put(t, "Salteador", 17, 5)
	if _, err := x.grapple(t, x.master, "Goblin 1", "Salteador", 10); err != nil {
		t.Fatalf("a goblin grappling a bandit error = %v", err)
	}
}

func TestIssue1209_APlayersHalflingGrapplingTheOgreIsStillRefused(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	e := c.passTo(t, c.fight(t), "Brisa")
	c.aim(t, map[string][2]int32{"Brisa": {9, 7}, "Ogro": {10, 7}})
	x := &cx{armed: c.armed, e: e}
	_, err := x.grapple(t, c.bia, "Brisa", "Ogro", 10)
	wantContestBlocked(t, "a halfling grappling an ogre", err, playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_TARGET_TOO_BIG)
}
