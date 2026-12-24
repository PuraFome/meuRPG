package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Without a map, what the target's effects give an attack stands beside what the distance and the marks give it.

// goblinOnPensantus is the goblin's first attack on Pensantus that asks a distance, as the master's options list it, and its key.
func (a *armed) goblinOnPensantus(t *testing.T, e *playv1.Encounter) (*playv1.TargetInReach, string) {
	t.Helper()
	for _, at := range a.mustOptions(t, a.master, e, "Goblin").GetAttackTargets() {
		if tg := targetOf(a.mustOptions(t, a.master, e, "Goblin"), at.GetAttackKey(), "Pensantus"); len(tg.GetAtDistance()) > 0 {
			return tg, at.GetAttackKey()
		}
	}
	t.Fatal("the goblin has no attack on Pensantus")
	return nil, ""
}

// attackBeside is the goblin's attack on Pensantus from beside him, the d20 rolled by the app.
func (a *armed) attackBeside(t *testing.T, e *playv1.Encounter, key string) *playv1.AttackRoll {
	t.Helper()
	res, err := a.attackWithOffer(t, a.master, e, "Goblin", key, "Pensantus", "", func(r *playv1.RollAttackRequest) {
		inAppRoll(r)
		r.Distance = farBeside
	})
	if err != nil {
		t.Fatalf("RollAttack: %v", err)
	}
	return res.GetRoll()
}

// wantEverywhere checks that the target's mode, each of its distances and the roll carry the kind.
func wantEverywhere(t *testing.T, tg *playv1.TargetInReach, roll *playv1.AttackRoll, kind playv1.AdvantageSourceKind) {
	t.Helper()
	if !carriesKind(tg.GetSources(), kind) || len(tg.GetAtDistance()) == 0 || !carriesKind(roll.GetSources(), kind) {
		t.Errorf("sources: target %v, %d distances, roll %v; want %v in each", tg.GetSources(), len(tg.GetAtDistance()), roll.GetSources(), kind)
	}
	if slices.ContainsFunc(tg.GetAtDistance(), func(d *playv1.TargetAtDistance) bool { return !carriesKind(d.GetSources(), kind) }) {
		t.Errorf("a distance has no %v: %v", kind, tg.GetAtDistance())
	}
}

func TestDistance_BlurAndInvisibilityStandBesideTheDistance(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		prepare func(t *testing.T, a *armed, e *playv1.Encounter)
		kind    playv1.AdvantageSourceKind
	}{
		"blur": {func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.blur(t, e)
		}, targetEffectSource},
		"invisible": {func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.setConditions(t, e, "Pensantus", "condition:invisible")
		}, playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_INVISIBLE_TARGET},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newBlurrers(t)
			e := a.theatreThree(t)
			e = a.passTo(t, e, "Pensantus")
			c.prepare(t, a, e)
			e = a.passTo(t, e, "Goblin")
			tg, key := a.goblinOnPensantus(t, e)
			wantEverywhere(t, tg, a.attackBeside(t, e, key), c.kind)
			a.wantBeside(t, "after the attack", map[string][]string{"Pensantus": {"Goblin"}})
		})
	}
}

func TestDistance_MirrorImageStandsBesideTheDistance(t *testing.T) {
	t.Parallel()
	a := newMirrorers(t)
	e := a.theatreCasters(t, 1)
	a.mirror(t, e)
	e = a.passTo(t, e, "Goblin")
	tg, key := a.goblinOnPensantus(t, e)
	if tg.GetDuplicates() != 3 || len(tg.GetAtDistance()) == 0 {
		t.Errorf("target: %d duplicates, %d distances; want 3 and some", tg.GetDuplicates(), len(tg.GetAtDistance()))
	}
	a.h.roller.queue(15, 20)
	if roll := a.attackBeside(t, e, key); roll.GetDuplicateRoll() == nil {
		t.Errorf("the roll met no duplicate: %v", roll)
	}
	a.wantBeside(t, "after the attack", map[string][]string{"Pensantus": {"Goblin"}})
}
