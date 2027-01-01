package characters

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

func wantKeptCounts(t *testing.T, step string, v *playv1.CharacterVitals, successes, failures int32) {
	t.Helper()
	if v.GetDeathSuccesses() != successes || v.GetDeathFailures() != failures {
		t.Errorf("%s: the counts = %d successes and %d failures, want %d and %d", step, v.GetDeathSuccesses(), v.GetDeathFailures(), successes, failures)
	}
}

// The counts stand in the vitals at 0 hit points and nowhere else, whatever the row says.
func TestTheVitalsCarryTheDeathSaveCountsOnlyAtZeroHitPoints(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		hp                  *int32
		successes, failures int32
	}{
		"at 0 hit points": {new(int32(0)), 1, 2},
		"with hit points": {new(int32(3)), 0, 0},
		"never set, full": {nil, 0, 0},
	} {
		row := vitalsRow{ID: "c1", HitPointsCurrent: c.hp, DeathSuccesses: new(int32(1)), DeathFailures: new(int32(2))}
		wantKeptCounts(t, name, vitalsToProto(row, wizard3()), c.successes, c.failures)
	}
}

// Every read of the vitals gives the counts, the one of a character that died too, and a correction that gives hit points
// answers with none.
func TestTheReadsOfTheVitalsCarryTheDeathSaveCounts(t *testing.T) {
	t.Parallel()
	tb := newVitalsDBTable(t)
	ctx, id := t.Context(), tb.wizard.GetId()
	adjust := func(hp int32) *playv1.CharacterVitals {
		_, after, err := tb.vitalsDBAdjust(tb.campaign, id, &playv1.AdjustCharacterVitalsRequest{HitPointsCurrent: &hp})
		if err != nil {
			t.Fatalf("AdjustVitals(%d) error = %v", hp, err)
		}
		return after
	}
	keep := func() {
		tx, err := tb.h.pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if err := tb.h.svc.SetKeptDeathSaves(ctx, tx, id, 1, 2); err != nil {
			t.Fatalf("SetKeptDeathSaves() error = %v", err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("commit: %v", err)
		}
	}
	adjust(0)
	keep()
	v, err := tb.h.svc.GetVitals(ctx, tb.campaign, id)
	if err != nil {
		t.Fatalf("GetVitals() error = %v", err)
	}
	wantKeptCounts(t, "GetVitals", v, 1, 2)
	all, err := tb.h.svc.ListVitals(ctx, tb.campaign)
	if err != nil {
		t.Fatalf("ListVitals() error = %v", err)
	}
	for _, v := range all {
		if v.GetCharacterId() == id {
			wantKeptCounts(t, "ListVitals", v, 1, 2)
		}
	}
	wantKeptCounts(t, "a correction that gives hit points", adjust(4), 0, 0)
	adjust(0)
	keep()
	if _, err := tb.h.pool.Exec(ctx, `UPDATE characters SET status = 'dead', died_at = now() WHERE id = $1`, id); err != nil {
		t.Fatalf("the character dies: %v", err)
	}
	dead, err := tb.h.svc.getVitals(ctx, nil, tb.campaign, id, true)
	if err != nil {
		t.Fatalf("getVitals(withDead) error = %v", err)
	}
	wantKeptCounts(t, "the read of the dead", dead, 1, 2)
}

// A fall at exhaustion 6 leaves three failures (UpsertVitals): the answer to the correction carries them.
func TestAFallAtExhaustionSixAnswersWithTheThreeFailures(t *testing.T) {
	t.Parallel()
	tb := newVitalsDBTable(t)
	ctx, id := t.Context(), tb.wizard.GetId()
	tx, err := tb.h.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, _, err := tb.h.svc.SetExhaustion(ctx, tx, tb.campaign, id, 6); err != nil {
		t.Fatalf("SetExhaustion(6) error = %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	_, after, err := tb.vitalsDBAdjust(tb.campaign, id, &playv1.AdjustCharacterVitalsRequest{HitPointsCurrent: new(int32(0))})
	if err != nil {
		t.Fatalf("AdjustVitals(0) error = %v", err)
	}
	wantKeptCounts(t, "the answer to the fall", after, 0, 3)
}
