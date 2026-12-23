package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A druid in a beast form keeps one pool of temporary hit points, which takes damage first and
// is kept or raised by a grant (SRD 5.1, "Temporary Hit Points"; Wild Shape). These need the database.

const heroismSpell = "spell:heroism"

// shapePools are the druid's temporary hit points and the beast's hit points.
type shapePools struct{ temp, beast int32 }

func (a *armed) pools(t *testing.T) shapePools {
	t.Helper()
	v := a.vitals(t, a.bri)
	return shapePools{v.GetHitPointsTemporary(), v.GetWildShape().GetHitPointsCurrent()}
}

// formWolfFight starts the combat with Sálvia on turn, gives her temp temporary hit points and has
// her take the wolf's form.
func formWolfFight(t *testing.T, temp int32) (*shapers, *playv1.Encounter) {
	t.Helper()
	s := newShapers(t)
	e := s.fight(t)
	s.setTemp(t, s.bri, temp)
	s.mustAssume(t, s.bia, s.bri, wolfKey)
	return s, e
}

// strikeSalvia has the Capitão hit Sálvia and the master apply amount.
func (s *shapers) strikeSalvia(t *testing.T, e *playv1.Encounter, amount int32) {
	t.Helper()
	e = s.passTo(t, e, "Capitão Goblin")
	hit := s.mustAttack(t, s.master, e, "Capitão Goblin", sword, "Sálvia", d20(19))
	id := hit.GetPendingDamage().GetId()
	s.mustDamage(t, s.master, e, id, typedDamage(4))
	zeroHPApply(t, s.armed, e, id, amount)
}

func TestDamageToABeastTakesTheTemporaryHitPointsFirst(t *testing.T) {
	t.Parallel()
	s, e := formWolfFight(t, 5)
	full := s.pools(t).beast
	s.strikeSalvia(t, e, 7)
	if got, want := s.pools(t), (shapePools{0, full - 2}); got != want {
		t.Errorf("after 7 damage (temporary, wolf) = %v, want %v", got, want)
	}
}

func TestUndoOfADamageToABeastGivesBackBothPools(t *testing.T) {
	t.Parallel()
	s, e := formWolfFight(t, 5)
	before := s.pools(t)
	s.strikeSalvia(t, e, 7)
	if got, want := s.pools(t), (shapePools{0, before.beast - 2}); got != want {
		t.Fatalf("after 7 damage (temporary, wolf) = %v, want %v", got, want)
	}
	if err := s.undo(t, s.master, e, lastUndoable(t, s.armed)); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	if got := s.pools(t); got != before {
		t.Errorf("after the undo (temporary, wolf) = %v, want %v", got, before)
	}
}

// heroismFight is formWolfFight with Heroism on Sálvia, taken to her next turn, where it grants.
func heroismFight(t *testing.T, temp int32) (*shapers, *playv1.Encounter) {
	t.Helper()
	s, e := formWolfFight(t, temp)
	s.mustAddEffect(t, e, heroismSpell, []string{"Sálvia"}, withCaster(t, s.armed, "Pensantus"))
	e = s.nextTurnOf(t, e, "Sálvia")
	return s, e
}

func TestAGrantInABeastFormKeepsTheLargerPool(t *testing.T) {
	t.Parallel()
	s, _ := heroismFight(t, 8)
	if got := s.pools(t).temp; got != 8 {
		t.Errorf("temporary hit points after Heroism's grant = %d, want the 8 kept", got)
	}
}

func TestHeroismEndingOnABeastTakesItsTemporaryHitPoints(t *testing.T) {
	t.Parallel()
	s, e := heroismFight(t, 0)
	if got := s.pools(t).temp; got == 0 {
		t.Fatal("Heroism granted no temporary hit points at the start of the turn")
	}
	if err := s.coreEndEffect(t, e, "Sálvia", heroismSpell, playv1.EffectEndScope_EFFECT_END_SCOPE_THIS); err != nil {
		t.Fatalf("EndLastingEffect(heroism) error = %v", err)
	}
	if got := s.pools(t).temp; got != 0 {
		t.Errorf("temporary hit points after Heroism ended = %d, want 0", got)
	}
}

// Guard: Power Word Kill is no damage, so the pool stays and nothing carries over.
func TestGuardPowerWordKillOnABeastLeavesTheTemporaryHitPoints(t *testing.T) {
	t.Parallel()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		spells := []string{wordKill}
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 17,
			abilities(10, 14, 12, 18, 8), nil, []string{fireBolt}, spells, spells)
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:druid", "race:half-elf", 5, abilities(10, 12, 14, 10, 8), nil, nil, nil, []string{conjureAnimals})
	})
	e := a.castersFight(t, 1)
	a.setTemp(t, a.bri, 5)
	e = a.passTo(t, e, "Brisa")
	a.mustAssume(t, a.bia, a.bri, wolfKey)
	hp := a.vitals(t, a.bri).GetHitPointsCurrent()
	e = a.passTo(t, e, "Pensantus")
	a.mustCast(t, a.ana, e, "Pensantus", wordKill, slotOfLevel(9), a.at(t, "Brisa"), noCastRoll)
	v := a.vitals(t, a.bri)
	if v.GetWildShape() != nil || v.GetHitPointsCurrent() != hp || v.GetHitPointsTemporary() != 5 {
		t.Errorf("after Power Word Kill: form %v, %d hit points, %d temporary; want no form, %d and 5", v.GetWildShape(), v.GetHitPointsCurrent(), v.GetHitPointsTemporary(), hp)
	}
}

func TestATrapOutsideACombatTakesTheTemporaryHitPointsBeforeTheBeast(t *testing.T) {
	t.Parallel()
	r := newTrapRigOn(t, druidCave(t))
	p := r.trap(t, "Poço", 12, 7, manualTrap, pit("2d6"))
	r.place(t, r.toren.GetId(), 12, 7)
	r.setTemp(t, r.toren, 5)
	r.mustAssume(t, r.caio, r.toren, wolfKey)
	full := r.vitals(t, r.toren).GetWildShape().GetHitPointsCurrent()
	if _, err := r.fireByHand(t, p, r.toren.GetId()); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
	r.applyOnlyTrapDamage(t, new(int32(7)))
	v := r.vitals(t, r.toren)
	got := shapePools{v.GetHitPointsTemporary(), v.GetWildShape().GetHitPointsCurrent()}
	if want := (shapePools{0, full - 2}); got != want {
		t.Errorf("after 7 damage of a trap (temporary, wolf) = %v, want %v", got, want)
	}
}

// applyOnlyTrapDamage applies the only trap damage waiting, with the amount (nil for the rolled one).
func (r *trapRig) applyOnlyTrapDamage(t *testing.T, amount *int32) {
	t.Helper()
	d := r.onlyTrapDamage(t)
	if _, err := r.settleTrapDmg(t, true, newKey(), d.GetId(), amount); err != nil {
		t.Fatalf("ApplyTrapDamage() error = %v", err)
	}
}

func (r *trapRig) onlyTrapDamage(t *testing.T) *playv1.TrapDamage {
	t.Helper()
	d := r.trapDamages(t)
	if len(d) != 1 {
		t.Fatalf("trap damages = %v, want one", d)
	}
	return d[0]
}
