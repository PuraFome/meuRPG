package play

import (
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A character's resistance halves every damage of its type, whatever deals it (SRD 5.1,
// "Damage Resistance and Vulnerability"). Toren is a tiefling, resistant to fire. These need the database.

const fireDamageKey = "damage-type:fire"

func tieflingToren(t *testing.T, a *armed) {
	t.Helper()
	tieflingPair(t, a)
	a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, abilities(10, 16, 14, 10, 8), []string{rapier}, nil)
}

// tieflingPair makes Toren and Pensantus, leaving Bia's character to the caller.
func tieflingPair(t *testing.T, a *armed) {
	t.Helper()
	a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:tiefling", 3, abilities(16, 14, 14, 10, 14), []string{battleaxe}, nil)
	a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, abilities(10, 14, 12, 16, 8), nil, []string{fireBolt})
}

func newFireRig(t *testing.T) (*trapRig, *mapsv1.MapPoint) {
	t.Helper()
	r := newTrapRigOn(t, newCaveFrom(t, func(a *armed) { tieflingToren(t, a) }))
	p := r.trap(t, "Fogo", 12, 7, manualTrap, func(s *mapsv1.TrapSpec) {
		s.Effect = &rulesv1.TrapEffect{Damage: []*rulesv1.TrapDamage{{Dice: "2d6", DamageTypeKey: fireDamageKey}}}
	})
	return r, p
}

// fireOnToren is the id of the fire damage waiting on Toren. A trap's and an effect's damage
// have no attacker, so no turn's options list them.
func (a *armed) fireOnToren(t *testing.T) string {
	t.Helper()
	var id string
	err := a.h.pool.QueryRow(t.Context(), `SELECT id FROM pending_damages WHERE target_id = $1 AND damage_type = $2 AND status = 'rolled'`,
		a.id(t, "Toren"), fireDamageKey).Scan(&id)
	if err != nil {
		t.Fatalf("find the fire damage waiting on Toren: %v", err)
	}
	return id
}

// wantHalved applies the fire waiting on Toren with no override: it carries the resistance step
// and he loses the halved amount.
func (a *armed) wantHalved(t *testing.T, e *playv1.Encounter, rolled, lands int32) {
	t.Helper()
	id := a.fireOnToren(t)
	var p *playv1.PendingDamage
	a.wantLoses(t, lands, func() {
		var err error
		if p, err = a.settle(t, a.master, e, id, true); err != nil {
			t.Fatalf("ApplyPendingDamage() error = %v", err)
		}
	})
	if p.GetAmount() != rolled || len(p.GetSteps()) == 0 || p.GetAmountAfterSteps() != lands {
		t.Errorf("fire = %d, steps %v, after %d; want %d, a resistance step and %d", p.GetAmount(), p.GetSteps(), p.GetAmountAfterSteps(), rolled, lands)
	}
}

// wantLoses runs do and checks Toren's hit points fall by n.
func (a *armed) wantLoses(t *testing.T, n int32, do func()) {
	t.Helper()
	before := a.vitals(t, a.toren).GetHitPointsCurrent()
	do()
	if got := before - a.vitals(t, a.toren).GetHitPointsCurrent(); got != n {
		t.Errorf("Toren lost %d hit points, want %d", got, n)
	}
}

// trapInCombat fires the fire trap on Toren in a combat, rolling 4 and 5.
func trapInCombat(t *testing.T) (*trapRig, *playv1.Encounter) {
	t.Helper()
	r, p := newFireRig(t)
	e := r.fight(t)
	toren := r.id(t, "Toren")
	r.h.roller.queue(4, 5)
	if _, err := r.fireRaw(t, p, func(q *playv1.FireTrapRequest) { q.TargetIds = []string{toren} }); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
	return r, e
}

func TestAResistantCharacterTakesHalfOfATrapsFireInCombat(t *testing.T) {
	t.Parallel()
	r, e := trapInCombat(t)
	r.wantHalved(t, e, 9, 4)
}

// Guard: the number the master sets lands as sent.
func TestGuardTheMastersNumberForAResistantCharacterLandsAsSent(t *testing.T) {
	t.Parallel()
	r, e := trapInCombat(t)
	id := r.fireOnToren(t)
	r.wantLoses(t, 6, func() { zeroHPApply(t, r.armed, e, id, 6) })
}

// burningToren is a fight where the web's fire burned Toren at the start of his turn, rolling 4 and 4.
func burningToren(t *testing.T) (*trapRig, *playv1.Encounter) {
	t.Helper()
	r, _ := newFireRig(t)
	e := r.start(t, plan{ // the fire lasts one round, so his turn comes after it is put on him
		npcs: []*playv1.Participant{{CharacterId: r.goblin.GetId()}}, npcRolls: []int{1}, reveal: []string{"Goblin"},
		players: map[string]int32{"Pensantus": 20, "Toren": 12, "Brisa": 8},
		at:      map[string][2]int32{"Toren": {6, 7}, "Pensantus": {5, 8}, "Brisa": {4, 7}, "Goblin": {18, 5}},
	})
	r.mustAddEffect(t, e, "effect:web-fire", []string{"Toren"}, nil)
	r.h.roller.queue(4, 4)
	e = r.passTo(t, e, "Toren")
	return r, e
}

func TestAResistantCharacterTakesHalfOfAnOngoingEffectsFire(t *testing.T) {
	t.Parallel()
	r, e := burningToren(t)
	r.wantHalved(t, e, 8, 4)
}

func TestAResistantCharacterTakesHalfOfAnNPCsHellishRebuke(t *testing.T) {
	t.Parallel()
	a := newArmedWith(t, func(a *armed) { tieflingToren(t, a) })
	npc := a.master.fullNPC(t, a.campaignID, "Diabrete", "race:tiefling", "class:fighter", 3, abilities(10, 12, 14, 10, 14), []string{rapier})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: npc.GetId()}}, npcRolls: []int{1},
		players: map[string]int32{"Toren": 20, "Pensantus": 5, "Brisa": 4}, reveal: []string{"Diabrete"},
		at: map[string][2]int32{"Toren": {3, 3}, "Diabrete": {4, 3}, "Pensantus": {10, 3}, "Brisa": {8, 8}},
	})
	if res := a.rebukeOn(t, e, "Toren", 2, 5, 5, 5); res.GetSaved() {
		t.Fatalf("Toren saved against the rebuke (%v), want the save failed", res.GetSave())
	}
	a.wantHalved(t, e, 15, 7)
}

// fireOutside fires the fire trap on Toren's token with no combat, rolling 4 and 5.
func fireOutside(t *testing.T) *trapRig {
	t.Helper()
	r, p := newFireRig(t)
	r.place(t, r.toren.GetId(), 12, 7)
	r.h.roller.queue(4, 5)
	if _, err := r.fireByHand(t, p, r.toren.GetId()); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
	return r
}

func TestOutsideACombatATrapsFireIsHalvedWhenTheMasterSetsNoAmount(t *testing.T) {
	t.Parallel()
	r := fireOutside(t)
	r.wantLoses(t, 4, func() { r.applyOnlyTrapDamage(t, nil) })
}

// Guard: an amount the master sets lands as sent.
func TestGuardOutsideACombatTheMastersAmountLandsAsSent(t *testing.T) {
	t.Parallel()
	r := fireOutside(t)
	r.wantLoses(t, 9, func() { r.applyOnlyTrapDamage(t, new(int32(9))) })
}

// The waiting damage outside a combat shows its steps and what lands, and the applied row keeps what landed.
func TestOutsideACombatTheTrapDamageRowCarriesItsSteps(t *testing.T) {
	t.Parallel()
	r := fireOutside(t)
	d := r.onlyTrapDamage(t)
	if d.GetAmount() != 9 || len(d.GetSteps()) != 1 || d.GetAmountAfterSteps() != 4 {
		t.Fatalf("waiting damage = %d, steps %v, after %d; want 9, one step and 4", d.GetAmount(), d.GetSteps(), d.GetAmountAfterSteps())
	}
	res := applyTrap(t, r.armed, d.GetId(), newKey())
	if got := res.GetDamage(); got.GetAppliedAmount() != 4 || len(got.GetSteps()) != 0 || got.AmountAfterSteps != nil {
		t.Errorf("applied damage = %v, want 4 applied and no steps", got)
	}
}

// The steps come first, then the damage lands, then the concentration DC is of what landed (SRD 5.1): 10d6 of 6s is
// 60, halved to 30, so DC 15.
func TestOutsideACombatTheConcentrationDCOfAResistantCasterIsOfTheHalvedDamage(t *testing.T) {
	t.Parallel()
	c := newCaveFrom(t, func(a *armed) {
		tieflingPair(t, a)
		a.bri = a.bia.caster(t, a.campaignID, "Sálvia", "class:druid", "race:tiefling", 5, abilities(10, 12, 14, 16, 8), nil, nil, nil, []string{barkskinKey})
	})
	r := newTrapRigOn(t, c)
	p := r.trap(t, "Fogo", 12, 7, manualTrap, func(s *mapsv1.TrapSpec) {
		s.Effect = &rulesv1.TrapEffect{Damage: []*rulesv1.TrapDamage{{Dice: "10d6", DamageTypeKey: fireDamageKey}}}
	})
	cast := r.mustCastOut(t, r.bia, r.bri, barkskinKey, slotOfLevel(2), false, []*charactersv1.Character{r.bri}).GetCast()
	r.place(t, r.bri.GetId(), 12, 7)
	r.h.roller.queue(6, 6, 6, 6, 6, 6, 6, 6, 6, 6)
	if _, err := r.fireByHand(t, p, r.bri.GetId()); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
	before := r.vitals(t, r.bri).GetHitPointsCurrent()
	res := applyTrap(t, r.armed, r.onlyTrapDamage(t).GetId(), newKey())
	if lost := before - r.vitals(t, r.bri).GetHitPointsCurrent(); lost != 30 || res.GetConcentrationDc() != 15 || res.GetConcentrationCastId() != cast.GetId() {
		t.Errorf("lost %d, DC %d on cast %q; want 30, DC 15 on %q", lost, res.GetConcentrationDc(), res.GetConcentrationCastId(), cast.GetId())
	}
}

// The master's apply of a resistant character's trap and effect damage is taken back whole.
func TestUndoOfTheApplyOfAResistantCharactersFireTakesBackWhatLanded(t *testing.T) {
	t.Parallel()
	t.Run("a trap", func(t *testing.T) {
		t.Parallel()
		r, e := trapInCombat(t)
		id := r.fireOnToren(t)
		newUndoWatch(t, r.armed).run(t, "a trap's fire applied", nil, func() {
			if _, err := r.armed.settle(t, r.master, e, id, true); err != nil {
				t.Fatalf("ApplyPendingDamage() error = %v", err)
			}
		})
	})
	t.Run("an effect", func(t *testing.T) {
		t.Parallel()
		r, e := burningToren(t)
		id := r.fireOnToren(t)
		newUndoWatch(t, r.armed).run(t, "an effect's fire applied", nil, func() {
			if _, err := r.armed.settle(t, r.master, e, id, true); err != nil {
				t.Fatalf("ApplyPendingDamage() error = %v", err)
			}
		})
	})
}

// Slow Fall takes its points off the fall before the resistance (SRD 5.1): a raging monk's 30 points of bludgeoning
// are 10 after it and 5 landing, and the undo gives back the 30 and the 15.
func TestSlowFallOfARagingMonkComesBeforeTheResistanceAndUndoes(t *testing.T) {
	t.Parallel()
	c := newCaveOf(t, 3, []string{magicMissileSpell}, func(a *armed) *charactersv1.Character {
		return a.caio.createSheet(t, a.campaignID, "Toren", charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, &charactersv1.FullSheet{
			BaseScores: abilities(14, 16, 14, 14, 8), RaceKey: "race:human",
			Classes: []*charactersv1.ClassLevel{classLevel("class:monk", 4, ""), classLevel("class:barbarian", 1, "")},
		})
	})
	r := newTrapRigOn(t, c)
	r.trap(t, "Fosso", 9, 7, pit("6d6"), func(s *mapsv1.TrapSpec) { s.PresetKey = "trap:simple-pit" })
	e := r.fight(t)
	e, err := r.action(t, r.caio, e, "Toren", "feature:rage")
	if err != nil {
		t.Fatalf("TakeAction(Rage) error = %v", err)
	}
	r.h.roller.queue(fiveSixTimes()...)
	r.torenFalls(t)
	wantFall := func(when string, amount, after int32) {
		t.Helper()
		var gotAmount, gotAfter *int32
		if err := r.h.pool.QueryRow(t.Context(), `SELECT amount, after_steps FROM pending_damages WHERE target_id = $1 AND trap_point_id IS NOT NULL`,
			r.id(t, "Toren")).Scan(&gotAmount, &gotAfter); err != nil {
			t.Fatalf("read Toren's fall: %v", err)
		}
		if gotAmount == nil || gotAfter == nil || *gotAmount != amount || *gotAfter != after {
			t.Errorf("%s: the fall = %v, after the steps %v; want %d and %d", when, gotAmount, gotAfter, amount, after)
		}
	}
	wantFall("before Slow Fall", 30, 15)
	id := r.windowOf(t, r.caio, slowFallKind).GetId()
	newUndoWatch(t, r.armed).run(t, "Slow Fall on a resistant monk", nil, func() {
		r.mustAnswer(t, r.caio, e, id, use)
		wantFall("after Slow Fall", 10, 5)
	})
	wantFall("after the undo", 30, 15)
}
