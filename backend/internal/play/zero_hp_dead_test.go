package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// Instant death (SRD 5.1: the damage left after reaching 0 hit points, or all of it at 0, that equals
// or passes the hit point maximum kills) and the dead, who regain no hit points. The engine leaves
// three death save failures for the master to confirm. A test whose comment says "guard" fixes a
// rule that the others must not change.

// torenMax is Toren's hit point maximum.
func torenMax(t *testing.T, a *armed) int32 {
	t.Helper()
	return a.vitals(t, a.toren).GetHitPointsMax()
}

// massive is a hit on Toren with hp hit points and temp temporary ones, applied for the amount that
// leaves extra more than the maximum after reaching 0.
func massive(t *testing.T, hp, temp, extra int32) (*armed, *playv1.Encounter, string, int32) {
	t.Helper()
	a, e, id := zeroHPHit(t, false, hp, temp)
	return a, e, id, temp + hp + torenMax(t, a) + extra
}

func TestZeroHPInstantDeath(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		hp, temp, extra int32
		want            deathTally
		added           int32
	}{
		"from hit points":          {5, 0, 0, deathTally{failures: 3}, 3},
		"at 0":                     {0, 0, 0, deathTally{failures: 3}, 3},
		"at 0 past temporary":      {0, 5, 0, deathTally{failures: 3}, 3},
		"at 0 with temporary less": {0, 5, -1, deathTally{failures: 1}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, id, amount := massive(t, c.hp, c.temp, c.extra)
			zeroHPApply(t, a, e, id, amount)
			wantTally(t, a, "Toren", c.want)
			if got := appliedLine(t, a, a.master, e).GetDeathFailuresAdded(); got != c.added {
				t.Errorf("failures added = %d, want %d", got, c.added)
			}
		})
	}
}

// Guard: one point less than the maximum left over only drops the character.
func TestZeroHPGuardOneLessThanTheMaximumOnlyDrops(t *testing.T) {
	t.Parallel()
	a, e, id, amount := massive(t, 5, 0, -1)
	zeroHPApply(t, a, e, id, amount)
	wantTally(t, a, "Toren", deathTally{})
}

// The state is DYING to the master, DOWN to the players, and only ConfirmDeath makes him dead.
func TestZeroHPInstantDeathWaitsForTheMasterToConfirm(t *testing.T) {
	t.Parallel()
	a, e, id, amount := massive(t, 5, 0, 0)
	zeroHPApply(t, a, e, id, amount)
	for who, c := range map[string]struct {
		u    *user
		want playv1.CombatantState
	}{
		"master":         {a.master, playv1.CombatantState_COMBATANT_STATE_DYING},
		"owner":          {a.caio, playv1.CombatantState_COMBATANT_STATE_DOWN},
		"another player": {a.ana, playv1.CombatantState_COMBATANT_STATE_DOWN},
	} {
		if got := combatantState(a.get(t, c.u), "Toren"); got != c.want {
			t.Errorf("Toren's state for the %s = %v, want %v", who, got, c.want)
		}
	}
	if got := a.caio.character(t, a.toren).GetState(); got == charactersv1.CharacterState_CHARACTER_STATE_DEAD {
		t.Error("Toren is dead before the master confirmed it")
	}
	if _, err := a.master.combat.ConfirmDeath(t.Context(), connect.NewRequest(&playv1.ConfirmDeathRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Toren"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("ConfirmDeath() error = %v", err)
	}
}

// The amount the master applies decides, raised over the roll.
func TestZeroHPTheMastersAmountRaisedKillsOutright(t *testing.T) {
	t.Parallel()
	a, e, id := zeroHPHit(t, false, 1, 0) // the roll, 6, leaves less than the maximum
	zeroHPApply(t, a, e, id, 1+torenMax(t, a))
	wantTally(t, a, "Toren", deathTally{failures: 3})
}

// Guard: the amount the master applies decides, lowered under a massive roll.
func TestZeroHPGuardTheMastersAmountLoweredOnlyDrops(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.threeAndAGoblin(t)
	a.hurt(t, a.pens, 1)
	e = a.passTo(t, e, "Goblin")
	a.put(t, "Goblin", 9, 3) // next to Pensantus
	hit := a.mustAttack(t, a.master, e, "Goblin", sword, "Pensantus", d20(15))
	id := hit.GetPendingDamage().GetId()
	actionsRestRolled(t, a, e, id, 6) // 8 damage
	maximum := a.vitals(t, a.pens).GetHitPointsMax()
	if maximum > 7 {
		t.Fatalf("Pensantus's maximum = %d, want the roll of 8 to kill him from 1 hit point", maximum)
	}
	zeroHPApply(t, a, e, id, maximum)
	c := byLabel(t, a.get(t, a.master), "Pensantus")
	if v := a.vitals(t, a.pens); v.GetHitPointsCurrent() != 0 || c.GetDeathFailures() != 0 {
		t.Errorf("Pensantus = %d hit points, %d failures; want 0 and 0", v.GetHitPointsCurrent(), c.GetDeathFailures())
	}
}

// Guard: a discarded damage adds nothing.
func TestZeroHPGuardADiscardedDamageAddsNothing(t *testing.T) {
	t.Parallel()
	a, e, id := zeroHPHit(t, false, 0, 0)
	if _, err := a.settle(t, a.master, e, id, false); err != nil {
		t.Fatalf("DiscardPendingDamage() error = %v", err)
	}
	wantTally(t, a, "Toren", deathTally{})
}

// Relentless Endurance does not save from a massive damage, and the failures are there.
func TestZeroHPInstantDeathOfAHalfOrcKeepsItsTrait(t *testing.T) {
	t.Parallel()
	a, e := raceFight(t, "race:half-orc", "class:fighter", 1)
	a.hurt(t, a.toren, 5)
	amount := 5 + torenMax(t, a)
	e = a.passTo(t, e, "Goblin")
	zeroHPApply(t, a, e, goblinHitsRagna(t, a, e, 3), amount)
	wantTally(t, a, "Ragna", deathTally{failures: 3})
	if got := usedOf(a.vitals(t, a.toren), relentless); got != 0 {
		t.Errorf("Relentless Endurance used = %d, want 0", got)
	}
}

func TestZeroHPUndoOfInstantDeathGivesEverythingBack(t *testing.T) {
	t.Parallel()
	a, e, id, amount := massive(t, 5, 3, 0)
	a.undoes(t, "a massive damage", func() {
		zeroHPApply(t, a, e, id, amount)
		wantTally(t, a, "Toren", deathTally{failures: 3})
	})
	wantTally(t, a, "Toren", deathTally{hp: 5, temp: 3})
}

// A druid in a beast form takes what carries over, and a massive carry-over kills her outright.
func TestZeroHPInstantDeathThroughABeastForm(t *testing.T) {
	t.Parallel()
	s := newShapers(t)
	a := s.armed
	e := s.fight(t)
	s.mustAssume(t, s.bia, s.bri, wolfKey)
	s.correct(t, s.bri, func(r *playv1.AdjustCharacterVitalsRequest) {
		r.WildShapeHitPointsCurrent, r.HitPointsCurrent = new(int32(1)), new(int32(2))
	})
	maximum := a.vitals(t, s.bri).GetHitPointsMax()
	e = a.passTo(t, e, "Capitão Goblin")
	hit := a.mustAttack(t, a.master, e, "Capitão Goblin", sword, "Sálvia", d20(15))
	id := hit.GetPendingDamage().GetId()
	actionsRestRolled(t, a, e, id, 4)
	zeroHPApply(t, a, e, id, 1+2+maximum)
	c := byLabel(t, a.get(t, a.master), "Sálvia")
	if v := a.vitals(t, s.bri); v.GetHitPointsCurrent() != 0 || v.GetWildShape() != nil || c.GetDeathFailures() != 3 {
		t.Errorf("Sálvia = %d hit points, form %v, %d failures; want 0, none and 3", v.GetHitPointsCurrent(), v.GetWildShape(), c.GetDeathFailures())
	}
}

// Guard: an NPC that takes a massive damage is just defeated.
func TestZeroHPGuardAnNPCIsJustDefeated(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.threeAndAGoblin(t)
	if _, err := a.adjustHP(t, e, "Goblin", damageHP(6)); err != nil { // 1 of 7 left
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	hit := a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(20))
	actionsRestRolled(t, a, e, hit.GetPendingDamage().GetId(), 8) // at least 11 damage
	c := byLabel(t, a.get(t, a.master), "Goblin")
	if !c.GetDefeated() || c.GetDeathFailures() != 0 {
		t.Errorf("the goblin = defeated %v, %d failures; want defeated and none", c.GetDefeated(), c.GetDeathFailures())
	}
}

// ---- the mark on a pending damage ----

// pendingRowOf is the pending damage with the id in the turn options of the attacker as u reads them
// (nil when the list does not have it).
func pendingRowOf(t *testing.T, a *armed, u *user, e *playv1.Encounter, attacker, id string) *playv1.PendingDamage {
	t.Helper()
	list := a.mustOptions(t, u, e, attacker).GetPendingDamages()
	i := slices.IndexFunc(list, func(p *playv1.PendingDamage) bool { return p.GetId() == id })
	if i < 0 {
		return nil
	}
	return list[i]
}

// The master alone reads where a rolled damage kills outright: a player who rolls it, on another
// player's character, gets no mark in the reply nor in their own pending list.
func TestZeroHPInstantDeathMarkIsTheMastersAlone(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.threeAndAGoblin(t)
	a.correct(t, a.toren, func(r *playv1.AdjustCharacterVitalsRequest) {
		r.HitPointsCurrent, r.HitPointsTemporary = new(int32(5)), new(int32(3))
	})
	maximum := torenMax(t, a)
	e = a.passTo(t, e, "Pensantus")
	hit := a.mustAttack(t, a.ana, e, "Pensantus", fireBolt, "Toren", d20(15))
	id := hit.GetPendingDamage().GetId()
	reply := a.mustDamage(t, a.ana, e, id, typedDamage(4))
	if got := reply.GetPendingDamage().GetInstantDeath(); got != nil {
		t.Errorf("the player who rolled reads the mark %v", got)
	}
	if got := pendingRowOf(t, a, a.ana, e, "Pensantus", id).GetInstantDeath(); got != nil {
		t.Errorf("the player who rolled reads the mark %v in their list", got)
	}
	mark := pendingRowOf(t, a, a.master, e, "Pensantus", id).GetInstantDeath()
	if mark.GetFromAmount() != 3+5+maximum || mark.GetHitPointsMax() != maximum {
		t.Errorf("the master's mark = %v, want from %d with a maximum of %d", mark, 3+5+maximum, maximum)
	}
}

// ---- the dead regain nothing ----

// killed leaves the character at 0 hit points with three failed death saves.
func killed(t *testing.T, a *armed, c *charactersv1.Character, label string) {
	t.Helper()
	a.correct(t, c, hpIs(0))
	a.execSQL(t, `UPDATE combatants SET death_failures = 3 WHERE id = $1`, a.id(t, label))
}

// wantRefusedDead checks that call answers TARGET_DEAD and spends nothing.
func wantRefusedDead(t *testing.T, a *armed, call func() error) {
	t.Helper()
	before, events := a.snapshot(t), a.events(t)
	wantEncounterBlocked(t, call(), playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_TARGET_DEAD)
	if after := a.snapshot(t); after != before || a.events(t) != events {
		t.Errorf("the refused call spent something:\nbefore %s\nafter  %s", before, after)
	}
}

// zeroHPSpells are the spells of the rules content that work only on a creature at 0 hit points.
func zeroHPSpells(t *testing.T) []rules.SpellEntry {
	t.Helper()
	content, err := testRules()
	if err != nil {
		t.Fatalf("rules.LoadSRD() error = %v", err)
	}
	out := slices.DeleteFunc(content.ListSpells(rules.SpellFilter{}), func(s rules.SpellEntry) bool {
		fx, ok := content.SpellEffect(s.Key, 0)
		return !ok || fx.Kind != rules.SpellKindZeroHP
	})
	if len(out) == 0 {
		t.Fatal("no spell of the zero_hp_target kind")
	}
	return out
}

// zeroHPCleric is a party whose Brisa, a cleric 11, casts spell.
func zeroHPCleric(t *testing.T, spell rules.SpellEntry) *armed {
	t.Helper()
	return newArmedWith(t, func(a *armed) {
		scores := &rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 14, Intelligence: 10, Wisdom: 16, Charisma: 8}
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, scores, []string{battleaxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, scores, nil, []string{fireBolt})
		var cantrips, prepared []string
		if spell.Level == 0 {
			cantrips = []string{spell.Key}
		} else {
			prepared = []string{spell.Key}
		}
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 11, scores, []string{maceKey}, cantrips, nil, prepared)
	})
}

// castOnToren has Brisa cast spell on Toren, after prepare leaves him at 0.
func castOnToren(t *testing.T, spell rules.SpellEntry, prepare func(a *armed)) (*armed, func() error) {
	t.Helper()
	a := zeroHPCleric(t, spell)
	e := a.castersFight(t, 1)
	prepare(a)
	a.passTo(t, e, "Brisa")
	var slot *playv1.SpellSlot
	if spell.Level > 0 {
		slot = slotOfLevel(int32(spell.Level)) //nolint:gosec // a spell level is 0 to 9
	}
	return a, func() error {
		_, err := a.cast(t, a.bia, e, "Brisa", spell.Key, slot, a.at(t, "Toren"), noCastRoll)
		return err
	}
}

func TestZeroHPSpellsThatStabiliseRefuseTheDead(t *testing.T) {
	t.Parallel()
	for _, spell := range zeroHPSpells(t) {
		t.Run(spell.Key, func(t *testing.T) {
			t.Parallel()
			a, cast := castOnToren(t, spell, func(a *armed) { killed(t, a, a.toren, "Toren") })
			wantRefusedDead(t, a, cast)
		})
	}
}

// Guard: with two failures the spell still makes the character stable.
func TestZeroHPGuardSpellsThatStabiliseReachTwoFailures(t *testing.T) {
	t.Parallel()
	for _, spell := range zeroHPSpells(t) {
		t.Run(spell.Key, func(t *testing.T) {
			t.Parallel()
			a, cast := castOnToren(t, spell, func(a *armed) {
				a.correct(t, a.toren, hpIs(0))
				a.execSQL(t, `UPDATE combatants SET death_failures = 2 WHERE id = $1`, a.id(t, "Toren"))
			})
			if err := cast(); err != nil {
				t.Fatalf("CastSpell(%s) error = %v", spell.Key, err)
			}
			if got := combatantState(a.get(t, a.master), "Toren"); got != playv1.CombatantState_COMBATANT_STATE_STABLE {
				t.Errorf("Toren's state = %v, want STABLE", got)
			}
		})
	}
}

// deadHealing prepares a fight with a dead character and returns the call that tries to heal it.
type deadHealing func(t *testing.T) (*armed, func() error)

// runRefusals checks that each call is refused as dead and spends nothing.
func runRefusals(t *testing.T, cases map[string]deadHealing) {
	t.Helper()
	for name, prepare := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, call := prepare(t)
			wantRefusedDead(t, a, call)
		})
	}
}

func layOnHandsOnTheDead(t *testing.T) (*armed, func() error) {
	t.Helper()
	a := newResourceTable(t)
	e := a.resourceFight(t)
	killed(t, a, a.pens, "Nael")
	return a, func() error {
		_, err := a.layOnHands(t, a.caio, e, "Tavo", "Nael", healAmount(5))
		return err
	}
}

func preserveLifeOnTheDead(t *testing.T) (*armed, func() error) {
	t.Helper()
	a, e := channelTable(t, nil)
	killed(t, a, a.toren, "Toren")
	return a, func() error {
		_, err := a.takeActionRaw(t, a.bia, e, "Brisa", preserveLife, preserve(t, a, map[string]int32{"Toren": 10}))
		return err
	}
}

func TestZeroHPFeaturesRefuseTheDead(t *testing.T) {
	t.Parallel()
	runRefusals(t, map[string]deadHealing{"Lay on Hands": layOnHandsOnTheDead, "Preserve Life": preserveLifeOnTheDead})
}

// spellOnTheDead is Brisa casting spell, with a slot of level, on the dead Toren of the party that
// party makes.
func spellOnTheDead(party func(t *testing.T) *armed, spell string, level int32) deadHealing {
	return func(t *testing.T) (*armed, func() error) {
		t.Helper()
		a := party(t)
		e := a.castersFight(t, 1)
		killed(t, a, a.toren, "Toren")
		a.passTo(t, e, "Brisa")
		return a, func() error {
			_, err := a.cast(t, a.bia, e, "Brisa", spell, slotOfLevel(level), a.at(t, "Toren"), noCastRoll)
			return err
		}
	}
}

func potionOnTheDead(t *testing.T) (*armed, func() error) {
	t.Helper()
	f := newPotionFight(t, potionCommon)
	killed(t, f.armed, f.pens, "Pensantus")
	return f.armed, func() error {
		_, err := f.use(t, f.caio, f.toren, potionCommon, giveTo(f.pens))
		return err
	}
}

func tableActionOnTheDead(t *testing.T) (*armed, func() error) {
	t.Helper()
	a := fxTable(t, fxTrait("Fôlego da Mesa",
		fxPool(poolKey, "5", "long_rest"),
		&rulesv1.TableEffect{Type: "grant_action", Economy: "action", Resource: poolKey, Cost: "1", Heal: "1d6", TextPt: "Cura de teste."},
	))
	e := fxFight(t, a)
	killed(t, a, a.bri, "Brisa")
	key := fxActionKey(t, a, e, "Fôlego da Mesa")
	return a, func() error {
		_, err := fxUse(t, a, e, key, func(r *playv1.TakeActionRequest) {
			fxSpend(0)(r)
			r.HealTargetCombatantId = a.id(t, "Brisa")
		})
		return err
	}
}

// Guard: what gives hit points back refuses the dead.
func TestZeroHPGuardHealingRefusesTheDead(t *testing.T) {
	t.Parallel()
	runRefusals(t, map[string]deadHealing{
		"Cure Wounds":  spellOnTheDead(newCasters, cureWounds, 1),
		"Healing Word": spellOnTheDead(newCasters, healingWord, 1),
		"Aid":          spellOnTheDead(newTempHPCasters, aidSpell, 2),
		"Heal":         spellOnTheDead(newHPCasters, healSpell, 6),
		"potion":       potionOnTheDead,
		"table action": tableActionOnTheDead,
	})
}
