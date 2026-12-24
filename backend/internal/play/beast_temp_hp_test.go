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

// wizardAndDruid starts a combat with Pensantus, a wizard with the spell, and Brisa, a druid of the race in the wolf's form
// with temp temporary hit points; Pensantus is on turn.
func wizardAndDruid(t *testing.T, spell, race string, temp int32) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		spells := []string{spell}
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 17,
			abilities(10, 14, 12, 18, 8), nil, []string{fireBolt}, spells, spells)
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:druid", race, 5, abilities(10, 12, 14, 10, 8), nil, nil, nil, []string{conjureAnimals})
	})
	e := a.castersFight(t, 1)
	a.setTemp(t, a.bri, temp)
	e = a.passTo(t, e, "Brisa")
	a.mustAssume(t, a.bia, a.bri, wolfKey)
	e = a.passTo(t, e, "Pensantus")
	return a, e
}

// Power Word Kill is no damage, so the pool stays and nothing carries over; Sleep counts the beast's hit points (11), and the
// temporary ones (50, more than the pool of 40) do not count. A half-elf keeps Fey Ancestry in a beast form (SRD 5.1, Wild
// Shape), so Sleep passes over her: the form, the beast's hit points and the temporary ones stay.
func TestSpellsThatReadHitPointsLeaveTheTemporaryOnesOfABeast(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, spell string
		slot        *playv1.SpellSlot
		roll        func(*playv1.CastSpellRequest)
		race        string
		temp        int32
		keepsForm   bool
	}{
		{"Power Word Kill", wordKill, slotOfLevel(9), noCastRoll, "race:human", 5, false},
		{"Sleep", sleepSpell, slotOfLevel(1), poolInApp, "race:human", 50, false},
		{"Sleep on a half-elf", sleepSpell, slotOfLevel(1), poolInApp, "race:half-elf", 50, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, e := wizardAndDruid(t, tc.spell, tc.race, tc.temp)
			hp := a.vitals(t, a.bri).GetHitPointsCurrent()
			beast := a.pools(t).beast
			if tc.spell == sleepSpell {
				a.h.roller.queue(8, 8, 8, 8, 8)
			}
			a.mustCast(t, a.ana, e, "Pensantus", tc.spell, tc.slot, a.at(t, "Brisa"), tc.roll)
			v := a.vitals(t, a.bri)
			if (v.GetWildShape() != nil) != tc.keepsForm || v.GetHitPointsCurrent() != hp || v.GetHitPointsTemporary() != tc.temp {
				t.Errorf("after %s: form %v, %d hit points, %d temporary; want the form kept = %t, %d and %d", tc.name, v.GetWildShape(), v.GetHitPointsCurrent(), v.GetHitPointsTemporary(), tc.keepsForm, hp, tc.temp)
			}
			if got := v.GetWildShape().GetHitPointsCurrent(); tc.keepsForm && got != beast {
				t.Errorf("after %s: the beast has %d hit points, want %d", tc.name, got, beast)
			}
		})
	}
}

// The temporary hit points are spent once: a blow of them, the wolf's, her own and her maximum kills outright.
func TestABlowThroughTemporaryHitPointsAndABeastKillsAtTheMaximum(t *testing.T) {
	t.Parallel()
	s, e := formWolfFight(t, 5)
	v := s.vitals(t, s.bri)
	s.strikeSalvia(t, e, 5+v.GetWildShape().GetHitPointsCurrent()+v.GetHitPointsCurrent()+v.GetHitPointsMax())
	if got := byLabel(t, s.get(t, s.master), "Sálvia").GetDeathFailures(); got != 3 {
		t.Errorf("death failures after a blow that leaves the maximum over = %d, want 3", got)
	}
}

// The master's undo of a damage on a beast with temporary hit points, one that ends the form too, leaves no difference
// but the log's line of the form that ended.
func TestUndoOfADamageOnABeastWithTemporaryHitPoints(t *testing.T) {
	t.Parallel()
	ended := deltaOf("+", "ana bia caio master", "", `log R1 WILD_SHAPE id=# Sálvia>`)
	for name, tc := range map[string]struct {
		amount int32
		left   undoDelta
	}{"the beast stands": {7, nil}, "the form ends": {20, ended}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, e := formWolfFight(t, 5)
			e = s.passTo(t, e, "Capitão Goblin")
			hit := s.mustAttack(t, s.master, e, "Capitão Goblin", sword, "Sálvia", d20(19))
			id := hit.GetPendingDamage().GetId()
			s.mustDamage(t, s.master, e, id, typedDamage(4))
			newUndoWatch(t, s.armed).run(t, "a damage of "+name, tc.left, func() { zeroHPApply(t, s.armed, e, id, tc.amount) })
		})
	}
}

// The same for a grant of temporary hit points to a beast, by a feature of the table.
func TestUndoOfAGrantToABeast(t *testing.T) {
	t.Parallel()
	m := newFeatureTableOf(t, nil, func(a *armed) {
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:druid", "race:half-elf", 5, abilities(10, 12, 14, 10, 8), nil, nil, nil, []string{conjureAnimals})
	})
	e := m.passTo(t, m.castersFight(t, 1), "Brisa")
	m.mustAssume(t, m.bia, m.bri, wolfKey)
	e = m.passTo(t, e, "Pensantus")
	newUndoWatch(t, m.armed).run(t, "temporary hit points given to a beast", nil, func() {
		m.h.roller.queue(4)
		if _, err := m.use(t, m.ana, e, "Pensantus", "Brado", m.aim(t, "Brisa")); err != nil {
			t.Fatalf("UseFeature() error = %v", err)
		}
		if got := m.vitals(t, m.bri).GetHitPointsTemporary(); got != 2 {
			t.Fatalf("temporary hit points of the beast = %d, want 2", got)
		}
	})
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
