package play

import (
	"slices"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A player who is not the target's reads of a damage what they would read if what is hidden from them did not
// exist (RN-10, RN-20). Caio plays Toren (a tiefling, resistant to fire), Bia plays Brisa (a human) and Ana,
// Pensantus. These need the database.

// resistOn puts on the combatant an effect of the master that resists (or is immune to) a damage type: hidden
// from the players (visible false) or read by its owner alone.
func (a *armed) resistOn(t *testing.T, e *playv1.Encounter, label, kind, damageType string, visible bool, audience string) {
	t.Helper()
	mods := `[{"kind":"resistance","resistance_kind":"` + kind + `","damage_types":["` + damageType + `"]}]`
	a.execSQL(t, `INSERT INTO combatant_states (encounter_id, combatant_id, kind, started_round, created_at, group_id, source_key, source_kind, duration_kind, modifiers, player_visible, audience)
		SELECT encounter_id, id, 'effect', 1, now(), gen_random_uuid(), 'spell:bless', 'master', 'until_dismissed', $3::jsonb, $4, $5 FROM combatants WHERE encounter_id = $1 AND label = $2`,
		e.GetId(), label, mods, visible, audience)
}

// trapAmountFor is the amount of the trap's damage on the combatant in the log as u reads it.
func (a *armed) trapAmountFor(t *testing.T, u *user, label string) int32 {
	t.Helper()
	for _, l := range logEntries(a.log(t, u, a.get(t, u))) {
		for _, c := range l.GetTrap().GetCaught() {
			if c.GetTargetLabel() == label && len(c.GetDamages()) == 1 {
				return c.GetDamages()[0].GetAmount()
			}
		}
	}
	t.Fatalf("the log has no trap damage on %s", label)
	return 0
}

// hiddenReading is one case: whom the fire trap hits, the effect on them ("" audience for none), the number the
// master sets (nil to apply what the steps give) and what is read after the apply.
type hiddenReading struct {
	target, kind, audience string
	visible                bool
	set                    *int32
	applied, other         int32 // the master and the owner, and another player
}

func TestAReaderOfAnAppliedTrapDamageReadsNothingKeptFromThem(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]hiddenReading{
		"only public modifiers":                             {target: "Toren", applied: 4, other: 4},
		"a hidden immunity":                                 {target: "Toren", kind: "immune", audience: "all", applied: 0, other: 4},
		"a hidden immunity, the master's":                   {target: "Toren", kind: "immune", audience: "all", set: new(int32(3)), applied: 3, other: 3},
		"a hidden immunity, the master sends what it gives": {target: "Toren", kind: "immune", audience: "all", set: new(int32(0)), applied: 0, other: 0},
		"a hidden resistance alone":                         {target: "Brisa", audience: "all", applied: 4, other: 9},
		"an effect its owner reads alone":                   {target: "Brisa", audience: "owner", visible: true, applied: 4, other: 9},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tc.check(t)
		})
	}
}

// check fires the fire trap on the case's target in a combat, rolling 9, applies it and reads it as each viewer.
func (tc hiddenReading) check(t *testing.T) {
	t.Helper()
	r, p := newFireRig(t)
	e := r.fight(t)
	if tc.audience != "" {
		r.resistOn(t, e, tc.target, tc.kind, fireDamageKey, tc.visible, tc.audience)
	}
	target := r.id(t, tc.target)
	r.h.roller.queue(4, 5)
	if _, err := r.fireRaw(t, p, func(q *playv1.FireTrapRequest) { q.TargetIds = []string{target} }); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
	if got := r.trapAmountFor(t, r.ana, tc.target); got != 9 {
		t.Errorf("before the apply another player reads %d, want the roll, 9", got)
	}
	tc.apply(t, r, e, target)
	owner := map[string]*user{"Toren": r.caio, "Brisa": r.bia}[tc.target]
	for who, got := range map[string][2]int32{
		"the master":     {r.trapAmountFor(t, r.master, tc.target), tc.applied},
		"the owner":      {r.trapAmountFor(t, owner, tc.target), tc.applied},
		"another player": {r.trapAmountFor(t, r.ana, tc.target), tc.other},
	} {
		if got[0] != got[1] {
			t.Errorf("after the apply %s reads %d, want %d", who, got[0], got[1])
		}
	}
}

// apply has the master apply the damage waiting on the target.
func (tc hiddenReading) apply(t *testing.T, r *trapRig, e *playv1.Encounter, target string) {
	t.Helper()
	var id string
	if err := r.h.pool.QueryRow(t.Context(), `SELECT id FROM pending_damages WHERE target_id = $1 AND status = 'rolled'`, target).Scan(&id); err != nil {
		t.Fatalf("find the damage waiting on %s: %v", tc.target, err)
	}
	if tc.set != nil {
		zeroHPApply(t, r.armed, e, id, *tc.set)
	} else if _, err := r.armed.settle(t, r.master, e, id, true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
}

// An attack's line follows the same rule: Brisa's hidden resistance to the rapier is read in the amount by her
// player and the master alone.
func TestAReaderOfAnAppliedAttackReadsNoHiddenResistance(t *testing.T) {
	t.Parallel()
	a := newArmedWith(t, func(a *armed) { tieflingToren(t, a) })
	npc := a.master.fullNPC(t, a.campaignID, "Diabrete", "race:human", "class:fighter", 3, abilities(10, 12, 14, 10, 14), []string{rapier})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: npc.GetId()}}, npcRolls: []int{20},
		players: map[string]int32{"Toren": 5, "Pensantus": 4, "Brisa": 3}, reveal: []string{"Diabrete"},
		at: map[string][2]int32{"Brisa": {3, 3}, "Diabrete": {4, 3}, "Toren": {10, 3}, "Pensantus": {8, 8}},
	})
	a.resistOn(t, e, "Brisa", "resist", "damage-type:piercing", false, "all")
	hit := a.mustAttack(t, a.master, e, "Diabrete", rapier, "Brisa", d20(15))
	a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), typedDamage(6))
	brisa := a.id(t, "Brisa")
	read := func(u *user) int32 {
		for _, l := range logEntries(a.log(t, u, a.get(t, u))) {
			if l.GetTargetId() == brisa && l.GetDamage() != nil {
				return l.GetDamage().GetAmount()
			}
		}
		t.Fatal("the log has no attack on Brisa")
		return 0
	}
	rolled := read(a.ana)
	if _, err := a.settle(t, a.master, e, hit.GetPendingDamage().GetId(), true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	if other, own, master := read(a.ana), read(a.bia), read(a.master); other != rolled || own != rolled/2 || master != rolled/2 {
		t.Errorf("after the apply: another player %d, the owner %d, the master %d; want %d, %d and %d", other, own, master, rolled, rolled/2, rolled/2)
	}
}

// An ongoing effect's line on a player's character is its roll, to a player a hidden immunity is kept from as
// well, before the apply and after it.
func TestAnEffectsLineOnACharacterWithAHiddenImmunityIsItsRoll(t *testing.T) {
	t.Parallel()
	r, _ := newFireRig(t)
	e := r.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: r.goblin.GetId()}}, npcRolls: []int{1}, reveal: []string{"Goblin"},
		players: map[string]int32{"Pensantus": 20, "Toren": 12, "Brisa": 8},
		at:      map[string][2]int32{"Toren": {6, 7}, "Pensantus": {5, 8}, "Brisa": {4, 7}, "Goblin": {18, 5}},
	})
	r.mustAddEffect(t, e, "effect:web-fire", []string{"Toren"}, func(q *playv1.AddLastingEffectRequest) {
		q.PlayerVisible, q.Audience = new(true), playv1.EffectAudience_EFFECT_AUDIENCE_ALL // every player reads its line
	})
	r.resistOn(t, e, "Toren", "immune", fireDamageKey, false, "all")
	r.h.roller.queue(4, 4)
	e = r.passTo(t, e, "Toren")
	read := func() (amounts []int32) {
		for _, l := range logEntries(r.log(t, r.ana, r.get(t, r.ana))) {
			if f := l.GetEffect(); f.GetChange() == playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_DAMAGE {
				amounts = append(amounts, f.GetAmount())
			}
		}
		return amounts
	}
	if got := read(); !slices.Equal(got, []int32{8}) {
		t.Errorf("before the apply another player reads %v, want [8]", got)
	}
	if _, err := r.armed.settle(t, r.master, e, r.fireOnToren(t), true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	if got := read(); !slices.Equal(got, []int32{8}) {
		t.Errorf("after the apply another player reads %v, want [8]", got)
	}
}

// A trap's damage that waits from outside a combat counts the rage of the character as it is when applied: a
// barbarian raging in a running combat takes half of 9 bludgeoning.
func TestATrapDamageOutsideACombatCountsTheRageOfARunningCombat(t *testing.T) {
	t.Parallel()
	c := newCaveOf(t, 3, []string{magicMissileSpell}, func(a *armed) *charactersv1.Character {
		return a.caio.createSheet(t, a.campaignID, "Toren", charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, &charactersv1.FullSheet{
			BaseScores: abilities(14, 16, 14, 14, 8), RaceKey: "race:human", Classes: []*charactersv1.ClassLevel{classLevel("class:barbarian", 1, "")},
		})
	})
	r := newTrapRigOn(t, c)
	p := r.trap(t, "Pedras", 12, 7, manualTrap, func(s *mapsv1.TrapSpec) {
		s.Effect = &rulesv1.TrapEffect{Damage: []*rulesv1.TrapDamage{{Dice: "2d6", DamageTypeKey: "damage-type:bludgeoning"}}}
	})
	r.place(t, r.toren.GetId(), 12, 7)
	r.h.roller.queue(4, 5)
	if _, err := r.fireByHand(t, p, r.toren.GetId()); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
	e := r.fight(t)
	if _, err := r.action(t, r.caio, e, "Toren", "feature:rage"); err != nil {
		t.Fatalf("TakeAction(Rage) error = %v", err)
	}
	d := r.onlyTrapDamage(t)
	if d.GetAmount() != 9 || d.GetAmountAfterSteps() != 4 {
		t.Fatalf("waiting damage = %d, steps %v, after %d; want 9 and 4", d.GetAmount(), d.GetSteps(), d.GetAmountAfterSteps())
	}
	r.wantLoses(t, 4, func() { applyTrap(t, r.armed, d.GetId(), newKey()) })
}

// The save of a zone answered by the master for a creature with Legendary Resistance keeps its modifiers from the
// players: the lich is immune to Cloudkill's poison, the master reads nothing taken and a player the roll, 20.
func TestAZonesAnsweredSaveKeepsTheModifiersOfACreatureFromThePlayers(t *testing.T) {
	t.Parallel()
	c := wardCave(t, damageMod(rulesv1.TableResistanceKind_TABLE_RESISTANCE_KIND_RESIST, "damage-type:cold"))
	e := c.lichFight(t)
	c.passTo(t, e, "Pensantus")
	c.mustCastArea(t, c.ana, "Pensantus", cloudkillKey, slotOfLevel(5), at(8, 7), nil)
	c.declineCounterspell(t)
	c.endTurnsUntilAsked(t, e)
	w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil || w.GetReactorId() != c.id(t, "Lich") {
		t.Fatalf("the lich in the cloud is not asked: windows = %v", c.windows(t, c.master))
	}
	c.h.roller.queue(4, 4, 4, 4, 4)
	if _, err := c.answerBoss(t, w, 1, false); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	read := func(u *user) (amounts []int32) {
		for _, l := range logEntries(c.log(t, u, c.get(t, u))) {
			if f := l.GetEffect(); f.GetSourceKey() == cloudkillKey && f.GetChange() == playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_SAVE_FAILED {
				amounts = append(amounts, f.GetAmount())
			}
		}
		return amounts
	}
	if got := read(c.master); !slices.Equal(got, []int32{0}) {
		t.Errorf("the master reads %v, want [0]: the lich is immune to poison", got)
	}
	if got := read(c.ana); !slices.Equal(got, []int32{20}) {
		t.Errorf("a player reads %v, want [20]: the roll", got)
	}
}

// A zone's line on a player's character is its roll to another player, before the apply and after it, when a hidden
// resistance halves what the character takes: Toren fails the save of a Cloudkill, 5d8 = 20, and loses 10.
func TestAZonesLineOnACharacterWithAHiddenResistanceIsItsRoll(t *testing.T) {
	t.Parallel()
	c := wardCave(t, damageMod(rulesv1.TableResistanceKind_TABLE_RESISTANCE_KIND_RESIST, "damage-type:cold"))
	e := c.zoneFight(t)
	c.resistOn(t, e, "Toren", "resist", "damage-type:poison", false, "all")
	c.passTo(t, e, "Pensantus")
	c.mustMove(t, c.master, "Toren", 15, 7) // far from Brisa and the ogre, so only Toren's player has a question to answer
	c.mustCastArea(t, c.ana, "Pensantus", cloudkillKey, slotOfLevel(5), at(15, 7), nil)
	c.passRaw(t, "Toren")
	w := c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil {
		t.Fatal("Toren's player has no question")
	}
	c.h.roller.queue(4, 4, 4, 4, 4)
	if _, err := c.rollEffectSave(t, c.caio, c.get(t, c.master), w.GetId(), effectSaveFace(2)); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	read := func() (amounts []int32) {
		for _, l := range logEntries(c.log(t, c.ana, c.get(t, c.ana))) {
			if f := l.GetEffect(); f.GetSourceKey() == cloudkillKey && f.GetChange() == playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_SAVE_FAILED {
				amounts = append(amounts, f.GetAmount())
			}
		}
		return amounts
	}
	if got := read(); !slices.Equal(got, []int32{20}) {
		t.Errorf("before the apply another player reads %v, want [20]: the roll", got)
	}
	var id string
	if err := c.h.pool.QueryRow(t.Context(), `SELECT id FROM pending_damages WHERE target_id = $1 AND effect_source_key = $2`, c.id(t, "Toren"), cloudkillKey).Scan(&id); err != nil {
		t.Fatalf("read the zone's damage: %v", err)
	}
	before := c.vitals(t, c.toren).GetHitPointsCurrent()
	if _, err := c.settle(t, c.master, e, id, true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	if lost := before - c.vitals(t, c.toren).GetHitPointsCurrent(); lost != 10 {
		t.Errorf("Toren lost %d hit points, want 10: the hidden resistance halves the 20", lost)
	}
	if got := read(); !slices.Equal(got, []int32{20}) {
		t.Errorf("after the apply another player reads %v, want [20]: the roll", got)
	}
}
