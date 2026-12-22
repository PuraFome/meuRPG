package play

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
	"github.com/PuraFome/meuRPG/backend/internal/rules/vision"
)

// A held attack replayed because its bard fell to a change made outside the combat's write (the master's correction, a trap's
// damage) is told to each player exactly as one replayed by the bard's pass: the fog and the roll mode are the ones of a change
// of the combat (RN-10, RN-31).

// blindSight is the sight of a fog map where the players named see no square.
type blindSight struct {
	users []string
	blind map[string]bool
}

func (b blindSight) Users() []string { return b.users }

func (b blindSight) Sees(userID string, _ grid.Square) bool { return !b.blind[userID] }

func (blindSight) CanSee(grid.Square, vision.Senses, grid.Square) bool { return true }

func (blindSight) KnownTerrain(context.Context, pgx.Tx, string) (grid.Terrain, error) {
	return grid.Terrain{}, nil
}

// replayTold is what each player and the master read of the Goblin's attack once it happened, and the damage it left to roll.
func replayTold(t *testing.T, drop func(t *testing.T, a *armed, e *playv1.Encounter, windowID string)) map[string][]string {
	t.Helper()
	a, e := reactorFight(t, loreBard)
	a.h.svc.SetFog(fogOf{sight: blindSight{users: []string{a.ana.id, a.caio.id, a.bia.id}, blind: map[string]bool{a.caio.id: true, a.bia.id: true}}})
	a.mustAttack(t, a.master, e, "Goblin", sword, "Toren", func(r *playv1.RollAttackRequest) {
		r.Roll = &playv1.RollAttackRequest_RollInApp{RollInApp: true}
	})
	w := a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS)
	if w == nil {
		t.Fatal("the bard has no Cutting Words window")
	}
	a.h.roller.queue(15, 15)
	drop(t, a, e, w.GetId())
	told := map[string][]string{}
	for who, u := range map[string]*user{"the master": a.master, "the bard's player": a.ana, "Toren's player": a.caio, "Brisa's player": a.bia} {
		for _, l := range a.logEntries(t, u, e) {
			if l.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_ATTACK {
				told[who] = append(told[who], fmt.Sprintf("%s -> %s: %v, dice %v, damage %t", l.GetActorLabel(), l.GetTargetLabel(), l.GetOutcome(), l.GetAttackRoll(), l.GetDamage() != nil))
			}
		}
	}
	told["pending damage"] = []string{fmt.Sprint(a.countOf(t, `SELECT count(*) FROM pending_damages`))}
	return told
}

// wantSameTold checks each reader is told in got what it is told in want.
func wantSameTold(t *testing.T, got, want map[string][]string) {
	t.Helper()
	for who, lines := range want {
		if !slices.Equal(got[who], lines) {
			t.Errorf("%s reads %q, want %q as after the pass", who, got[who], lines)
		}
	}
	for who, lines := range got {
		if _, ok := want[who]; !ok {
			t.Errorf("%s reads %q, want nothing as after the pass", who, lines)
		}
	}
}

func TestAReplayAfterAChangeOutsideTheCombatIsToldAsAfterAPass(t *testing.T) {
	t.Parallel()
	for name, drop := range map[string]func(t *testing.T, a *armed, e *playv1.Encounter, windowID string){
		"the master's correction": func(t *testing.T, a *armed, _ *playv1.Encounter, _ string) {
			t.Helper()
			a.correct(t, a.pens, hpIs(0))
		},
		"a trap's damage": func(t *testing.T, a *armed, _ *playv1.Encounter, _ string) {
			t.Helper()
			a.trapDrops(t, a.pens)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want := replayTold(t, func(t *testing.T, a *armed, e *playv1.Encounter, windowID string) {
				t.Helper()
				a.mustAnswer(t, a.ana, e, windowID, passAnswer)
			})
			if len(want["the master"]) != 1 {
				t.Fatalf("after the pass the master reads %q, want the attack", want["the master"])
			}
			wantSameTold(t, replayTold(t, drop), want)
		})
	}
}
