package play

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
)

// A write whose sight went stale reads it again for as long as its bound lasts, not a fixed number of times (#1899). These tests
// force the changes between the read and the lock through the test hook. They need the database (MEURPG_TEST_DATABASE_URL).

// changeUnder makes the hook move Toren under each of the first n reads of the sight that names a combat.
func (f *fogCave) changeUnder(t *testing.T, n int32) *atomic.Int32 {
	t.Helper()
	var inHook atomic.Bool
	reads := new(atomic.Int32)
	places := [][2]int32{{7, 12}, {6, 7}}
	f.h.svc.afterSightRead = func(id string) {
		if id == "" || !inHook.CompareAndSwap(false, true) { // the move reads a sight too
			return
		}
		defer inHook.Store(false)
		if r := reads.Add(1); r <= n {
			at := places[r%2]
			f.mustMove(t, f.master, "Toren", at[0], at[1])
		}
	}
	return reads
}

func TestAChangeGoesInOnceTheCombatStopsChanging(t *testing.T) {
	t.Parallel()
	f := newFogCave(t)
	e := f.fight(t)
	reads := f.changeUnder(t, 5)
	_, err := f.conditions(t, f.master, e, "Goblin 1", []string{"condition:prone"}, true, false)
	f.h.svc.afterSightRead = nil
	if err != nil {
		t.Fatalf("SetCombatantConditions() after five changes = %v, want ok", err)
	}
	if got := reads.Load(); got != 6 {
		t.Errorf("the sight was read %d times, want 6", got)
	}
}

// Five initiative rolls read the same sight before any of them is written, round after round: each round lets one in, so the
// last one reads five times.
func TestFiveInitiativeRollsAtOnceAllGoIn(t *testing.T) {
	t.Parallel()
	f := newFogCave(t)
	e := f.start(t, plan{npcs: []*playv1.Participant{{CharacterId: f.goblins.GetId(), Count: 2}}, npcRolls: []int{2, 2}, setup: true})
	rolls := []struct {
		u     *user
		label string
		face  int32
	}{{f.caio, "Toren", 18}, {f.ana, "Pensantus", 12}, {f.bia, "Brisa", 10}, {f.master, "Goblin 1", 8}, {f.master, "Goblin 2", 6}}
	reqs := make([]*playv1.SubmitInitiativeRequest, len(rolls))
	for i, r := range rolls {
		reqs[i] = &playv1.SubmitInitiativeRequest{
			CampaignId: f.campaignID, EncounterId: e.GetId(), CombatantId: f.id(t, r.label), IdempotencyKey: newKey(),
			Roll: &playv1.SubmitInitiativeRequest_D20Face{D20Face: r.face},
		}
	}

	var mu sync.Mutex
	left, waiting, gate := len(rolls), 0, make(chan struct{})
	f.h.svc.afterSightRead = func(string) {
		mu.Lock()
		round := gate
		if waiting++; waiting == left {
			close(gate)
			left, waiting, gate = left-1, 0, make(chan struct{})
		}
		mu.Unlock()
		select {
		case <-round:
		case <-time.After(10 * time.Second): // a roll that gave up never comes back: the others go on
		}
	}
	errs := make([]error, len(rolls))
	var wg sync.WaitGroup
	for i, r := range rolls {
		wg.Go(func() { _, errs[i] = r.u.combat.SubmitInitiative(t.Context(), connect.NewRequest(reqs[i])) })
	}
	wg.Wait()
	f.h.svc.afterSightRead = nil
	for i, r := range rolls {
		if errs[i] != nil {
			t.Errorf("SubmitInitiative(%s) = %v, want ok", r.label, errs[i])
		}
	}
	after := f.get(t, f.master)
	for _, r := range rolls {
		if c := byLabel(t, after, r.label); c.GetInitiativeFace() != r.face {
			t.Errorf("%s's d20 = %d, want %d", r.label, c.GetInitiativeFace(), r.face)
		}
	}
}

// A write inside SettlingSight that finds the settling's read stale leaves the retry to SettlingSight, which reads again:
// write alone would try the same read again (a cure cast from outside a fight goes this way).
func TestAStaleSettlingIsReadAgainBySettlingSight(t *testing.T) {
	t.Parallel()
	f := newFogCave(t)
	f.fight(t)
	reads := f.changeUnder(t, 1)
	w := combatWrite{
		m:   authz.Membership{CampaignID: f.campaignID, UserID: f.master.id, Role: authz.RoleMaster},
		key: newKey(), kind: eventSpellCastOutside,
	}
	err := f.h.svc.SettlingSight(t.Context(), f.campaignID, func(ctx context.Context) error {
		_, err := f.h.svc.write(ctx, w, func(c *combatTx) (any, error) {
			_, _, err := f.h.svc.fightOf(ctx, c, f.toren.GetId())
			return nil, err
		})
		return err
	})
	f.h.svc.afterSightRead = nil
	if err != nil {
		t.Fatalf("SettlingSight() after one change = %v, want ok", err)
	}
	if got := reads.Load(); got != 2 {
		t.Errorf("the combat was read %d times, want 2", got)
	}
}
