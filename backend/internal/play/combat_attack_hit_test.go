package play

import (
	"testing"
	"time"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// attackHitsOf are the attack_hit events of what a stream has now.
func attackHitsOf(evs []*playv1.WatchGameSessionResponse) []*playv1.WatchGameSessionResponse_AttackHit {
	var out []*playv1.WatchGameSessionResponse_AttackHit
	for _, ev := range evs {
		if h := ev.GetAttackHit(); h != nil {
			out = append(out, h)
		}
	}
	return out
}

// TestApplyingAnNPCsHitTellsOnlyTheTargetsPlayerWhoHit: the damage the master applies on an NPC's attack reaches
// the target's player as an attack hit (who, how much, what type), so the sheet does not call it an adjustment of the
// master's; a hidden attacker has no name in it, and another player hears nothing.
func TestApplyingAnNPCsHitTellsOnlyTheTargetsPlayerWhoHit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		hidden bool
		actor  string
	}{
		{"a visible attacker is named", false, "Goblin"},
		{"a hidden attacker has no name", true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, e := rollsTable(t)
			e = a.passTo(t, e, "Goblin")
			if tc.hidden {
				hideAgain(t, a, e, "Goblin")
			}
			target, other := a.bia.watch(t, a.campaignID), a.caio.watch(t, a.campaignID)
			target.setLag(50 * time.Millisecond) // the delivery is late: the test waits for it, it does not read the channel as it is
			a.h.roller.queue(4)
			hit := a.mustAttack(t, a.master, e, "Goblin", sword, "Brisa", rolledOnHidden(tc.hidden, 18))
			id := hit.GetPendingDamage().GetId()
			dmg := a.mustDamage(t, a.master, e, id, inAppDamage).GetPendingDamage()
			if got := attackHitsOf(a.streamHeard(t, target)); len(got) != 0 {
				t.Fatalf("an attack hit before the master applied the damage: %v", got)
			}
			if _, err := a.settle(t, a.master, e, id, true); err != nil {
				t.Fatalf("ApplyPendingDamage() error = %v", err)
			}
			got := attackHitsOf(a.streamHeard(t, target))
			if len(got) != 1 || got[0].GetId() != id || got[0].GetActorLabel() != tc.actor || got[0].GetAmount() != dmg.GetAmount() || got[0].GetDamageTypePt() != "cortante" {
				t.Fatalf("Brisa's player heard %v, want one hit %q by %q of %d cortante", got, id, tc.actor, dmg.GetAmount())
			}
			if heard := attackHitsOf(a.streamHeard(t, other)); len(heard) != 0 {
				t.Errorf("another player heard the hit: %v", heard)
			}
		})
	}
}

// appliedHit applies the damage with the master's key and amount, and returns the answer and the one hit the target's
// player heard.
func appliedHit(t *testing.T, a *armed, e *playv1.Encounter, w *watcher, id, key string, amount int32) (*playv1.ApplyPendingDamageResponse, *playv1.WatchGameSessionResponse_AttackHit) {
	t.Helper()
	res, err := a.actionsRestApply(t, a.master, e, id, func(r *playv1.ApplyPendingDamageRequest) { r.IdempotencyKey, r.Amount = key, &amount })
	if err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	got := attackHitsOf(a.streamHeard(t, w))
	if len(got) != 1 {
		t.Fatalf("the target's player heard %v, want one hit", got)
	}
	return res, got[0]
}

// wantTaken checks what the temporary hit points took in the hit, in the answer and in its repeat.
func wantTaken(t *testing.T, a *armed, e *playv1.Encounter, id, key string, amount int32, res *playv1.ApplyPendingDamageResponse, hit *playv1.WatchGameSessionResponse_AttackHit, want int32) {
	t.Helper()
	if hit.GetTemporaryTaken() != want || res.GetPendingDamage().GetTemporaryTaken() != want {
		t.Errorf("the temporary hit points took %d in the hit and %d in the answer, want %d", hit.GetTemporaryTaken(), res.GetPendingDamage().GetTemporaryTaken(), want)
	}
	again, err := a.actionsRestApply(t, a.master, e, id, func(r *playv1.ApplyPendingDamageRequest) { r.IdempotencyKey, r.Amount = key, &amount })
	if err != nil {
		t.Fatalf("ApplyPendingDamage() again error = %v", err)
	}
	if got := again.GetPendingDamage().GetTemporaryTaken(); got != want {
		t.Errorf("the repeat says %d, want %d", got, want)
	}
}

// wantNoneTakenInAList reads a list that holds a row: Toren's reaction attack leaves a damage waiting beside the applied one.
func wantNoneTakenInAList(t *testing.T, a *armed, e *playv1.Encounter) {
	t.Helper()
	if _, err := a.attackAs(t, a.master, e, "Toren", rapier, "Goblin", d20(19), true); err != nil {
		t.Fatalf("Toren's reaction attack error = %v", err)
	}
	if list := a.mustOptions(t, a.master, e, "Toren").GetPendingDamages(); len(list) != 1 || list[0].GetTemporaryTaken() != 0 {
		t.Errorf("Toren's list = %v, want one damage with no temporary hit points taken", list)
	}
}

func TestAHitSaysWhatTheTemporaryHitPointsTook(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name               string
		temp, amount, want int32
		down               bool
	}{
		{"they take none", 0, 5, 0, false},
		{"they take a part", 3, 8, 3, false},
		{"they take all", 20, 5, 5, false},
		{"at 0 hit points", 4, 9, 4, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, e := rollsTable(t)
			e = a.passTo(t, e, "Goblin")
			target := a.bia.watch(t, a.campaignID)
			a.h.roller.queue(4)
			id := a.mustAttack(t, a.master, e, "Goblin", sword, "Brisa", d20(18)).GetPendingDamage().GetId()
			a.mustDamage(t, a.master, e, id, inAppDamage)
			a.correct(t, a.bri, func(r *playv1.AdjustCharacterVitalsRequest) {
				r.HitPointsTemporary = &tc.temp
				if tc.down {
					r.HitPointsCurrent = new(int32)
				}
			})
			key := newKey()
			res, hit := appliedHit(t, a, e, target, id, key, tc.amount)
			if hit.GetNoAttackRoll() || hit.GetActorLabel() != "Goblin" {
				t.Errorf("the hit = %v, want the Goblin's, with an attack roll", hit)
			}
			wantTaken(t, a, e, id, key, tc.amount, res, hit, tc.want)
			wantNoneTakenInAList(t, a, e)
		})
	}
}

// The hook that keeps a character up when it would drop to 0 changes the hit points after the damage: what the temporary
// ones took stays what the damage found.
func TestWhatTheTemporaryHitPointsTookDoesNotCountTheHookThatKeepsTheCharacterUp(t *testing.T) {
	t.Parallel()
	a := stubbornTable(t)
	e := fxFight(t, a)
	a.hurt(t, a.toren, 5)
	a.setTemp(t, a.toren, 3)
	e = a.passTo(t, e, "Goblin")
	id := goblinHitsRagna(t, a, e, 3)
	res, err := a.actionsRestApply(t, a.master, e, id, actionsRestAmount(8))
	if err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	if got := res.GetPendingDamage().GetTemporaryTaken(); got != 3 {
		t.Errorf("the temporary hit points took %d, want 3", got)
	}
}

func TestAHitOnABeastFormSaysWhatTheTemporaryHitPointsTook(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		temp, want int32
	}{{"with some", 5, 5}, {"with none", 0, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, e := formWolfFight(t, tc.temp)
			e = s.passTo(t, e, "Capitão Goblin")
			target := s.bia.watch(t, s.campaignID)
			id := s.mustAttack(t, s.master, e, "Capitão Goblin", sword, "Sálvia", d20(19)).GetPendingDamage().GetId()
			s.mustDamage(t, s.master, e, id, typedDamage(4))
			key := newKey()
			res, hit := appliedHit(t, s.armed, e, target, id, key, 7)
			wantTaken(t, s.armed, e, id, key, 7, res, hit, tc.want)
		})
	}
}

// brisaCasterFight is a fight where an enemy wizard, first, casts at Brisa.
func brisaCasterFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		scores := abilities(16, 13, 14, 10, 8)
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, scores, []string{battleaxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:rogue", "race:human", 5, scores, []string{rapier}, nil)
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:barbarian", "race:human", 7, scores, []string{battleaxe}, nil)
	})
	spells := []string{"spell:fireball", "spell:acid-arrow", magicMissileSpell}
	id := a.master.bossCaster(t, a.campaignID, "Mago Sombrio", 7, []string{fireBolt}, spells, spells)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: id}}, npcRolls: []int{20}, reveal: []string{"Mago Sombrio"},
		at:      map[string][2]int32{"Mago Sombrio": {2, 5}, "Pensantus": {16, 3}, "Toren": {18, 3}, "Brisa": {5, 5}},
		players: map[string]int32{"Pensantus": 10, "Toren": 9, "Brisa": 8},
	})
	return a, e
}

// applyOnlyDamage rolls, when it still has to be, and applies the one damage that waits.
func applyOnlyDamage(t *testing.T, a *armed, e *playv1.Encounter, w *watcher) *playv1.WatchGameSessionResponse_AttackHit {
	t.Helper()
	var id, status string
	if err := a.h.pool.QueryRow(t.Context(), `SELECT id, status FROM pending_damages`).Scan(&id, &status); err != nil {
		t.Fatalf("find the damage that waits: %v", err)
	}
	if status == pendingAwaitingRoll {
		a.mustDamage(t, a.master, e, id, inAppDamage)
	}
	_, hit := appliedHit(t, a, e, w, id, newKey(), 4)
	return hit
}

// A damage that nobody rolled an attack for names nobody, a caster that is seen as a hidden one; a spell attack that
// rolled names its caster, the half it deals on a miss too.
func TestAHitNamesSomebodyOnlyWhenAnAttackWasRolled(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, spell string
		level       int32
		hidden      bool
		roll        func(*playv1.CastSpellRequest)
		noRoll      bool
		actor       string
	}{
		{"a save, the caster seen", "spell:fireball", 3, false, noCastRoll, true, ""},
		{"a save, the caster hidden", "spell:fireball", 3, true, noCastRoll, true, ""},
		{"a spell attack that hits", "spell:acid-arrow", 2, false, d20Face(19), false, "Mago Sombrio"},
		{"a spell attack that misses for half", "spell:acid-arrow", 2, false, d20Face(1), false, "Mago Sombrio"},
		{"a hidden spell attack", "spell:acid-arrow", 2, true, d20Faces(19, 19), false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, e := brisaCasterFight(t)
			if tc.hidden {
				hideAgain(t, a, e, "Mago Sombrio")
			}
			target := a.bia.watch(t, a.campaignID)
			a.mustCast(t, a.master, e, "Mago Sombrio", tc.spell, slotOfLevel(tc.level), a.at(t, "Brisa"), tc.roll)
			hit := applyOnlyDamage(t, a, e, target)
			if hit.GetNoAttackRoll() != tc.noRoll || hit.GetActorLabel() != tc.actor {
				t.Errorf("the hit = %v, want no_attack_roll %t and the actor %q", hit, tc.noRoll, tc.actor)
			}
		})
	}
}

func TestATrapsHitNamesNobody(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	p := r.trap(t, "Poço", 15, 12, manualTrap, pit("2d6"))
	e := r.fight(t)
	target := r.caio.watch(t, r.campaignID)
	if _, err := r.fireByHand(t, p, r.id(t, "Toren")); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
	hit := applyOnlyDamage(t, r.armed, e, target)
	if !hit.GetNoAttackRoll() || hit.GetActorLabel() != "" {
		t.Errorf("Toren's player heard %v, want nobody's name and no attack roll", hit)
	}
}
