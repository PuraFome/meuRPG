package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// What leaves a fight with a creature (RN-22, RN-39): who keeps its effects, the condition a failed save gives for
// longer than a minute, and a concentration that nobody holds any more.

const (
	poisonedKey  = "condition:poisoned"
	paralyzedKey = "condition:paralyzed"
)

// catalogEffect puts an effect of the catalog on the combatant, with no concentration unless a caster is named.
func (a *armed) catalogEffect(t *testing.T, e *playv1.Encounter, key, target, caster string) {
	t.Helper()
	req := &playv1.AddLastingEffectRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey(), CatalogKey: key, TargetIds: []string{a.id(t, target)},
	}
	if caster != "" {
		req.CasterId = a.id(t, caster)
	}
	if _, err := a.master.lasting.AddLastingEffect(t.Context(), connect.NewRequest(req)); err != nil {
		t.Fatalf("AddLastingEffect(%s) error = %v", key, err)
	}
}

// wantUntouched checks the combatant starts with no effect and no condition.
func (a *armed) wantUntouched(t *testing.T, label string) {
	t.Helper()
	c := byLabel(t, a.get(t, a.master), label)
	if len(c.GetEffects()) != 0 || len(c.GetConditions()) != 0 {
		t.Errorf("%s starts with the effects %v and the conditions %v, want none", label, c.GetEffects(), c.GetConditions())
	}
}

// goblinFight starts a combat with a bestiary goblin, "Duende", next to the party and the table's own goblin.
func (a *armed) goblinFight(t *testing.T) *playv1.Encounter {
	t.Helper()
	e := a.monsterSetup(t, true)
	a.h.roller.queue(20)
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Name, r.Hidden = "monster:goblin", 1, "Duende", new(false)
	})
	return a.begin(t, a.get(t, a.master))
}

func (a *armed) characterBehind(t *testing.T, label string) string {
	t.Helper()
	var id string
	if err := a.h.pool.QueryRow(t.Context(), `SELECT character_id FROM combatants WHERE id = $1`, a.id(t, label)).Scan(&id); err != nil {
		t.Fatalf("read the character behind %s: %v", label, err)
	}
	return id
}

// storeEffect writes a row on a character outside a combat, as an earlier fight left it.
func (a *armed) storeEffect(t *testing.T, characterID, key string, concentration bool) {
	t.Helper()
	if _, err := a.h.pool.Exec(t.Context(), `INSERT INTO character_effects (campaign_id, character_id, group_id, source_key, source_kind,
		concentration, condition_keys, modifiers, duration_kind, player_visible, audience, created_at)
		VALUES ($1, $2, gen_random_uuid(), $3, 'spell', $4, ARRAY['condition:paralyzed'], '[]', 'until_dismissed', true, 'all', now())`,
		a.campaignID, characterID, key, concentration); err != nil {
		t.Fatalf("store an effect: %v", err)
	}
}

func TestABestiaryMonsterOfANewFightStartsWithNothingOfTheLastOne(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	e := a.goblinFight(t)
	a.catalogEffect(t, e, "spell:hold-person", "Duende", "")
	a.catalogEffect(t, e, paralyzedKey, "Duende", "")
	monster := a.characterBehind(t, "Duende")
	a.endCombat(t, e)
	e = a.goblinFight(t)
	a.wantUntouched(t, "Duende")
	a.endCombat(t, e)

	// What an earlier fight left on the monster's character never enters.
	a.storeEffect(t, monster, "spell:hold-person", false)
	a.goblinFight(t)
	a.wantUntouched(t, "Duende")
}

func TestCopiesOfOneNPCKeepNothingAndASingleNPCAndAPlayerKeepTheirs(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	npc := a.acolyte(t)
	e := a.acolyteFight(t, npc, 2)
	a.catalogEffect(t, e, paralyzedKey, "Acolito 1", "")
	a.catalogEffect(t, e, paralyzedKey, "Toren", "")
	a.endCombat(t, e)
	e = a.acolyteFight(t, npc, 2)
	a.wantUntouched(t, "Acolito 1")
	a.wantUntouched(t, "Acolito 2")
	if !hasCondition(a.get(t, a.master), t, "Toren", paralyzedKey) {
		t.Error("the player's character lost its effect")
	}
	a.endCombat(t, e)

	e = a.acolyteFight(t, npc, 1)
	a.catalogEffect(t, e, paralyzedKey, "Acolito", "")
	a.endCombat(t, e)
	a.acolyteFight(t, npc, 1)
	if !hasCondition(a.get(t, a.master), t, "Acolito", paralyzedKey) {
		t.Error("the single named NPC lost its effect")
	}
}

// biteToren has the monster's attack hit Toren and the rider's save fail: Toren is poisoned.
func biteToren(t *testing.T, monster, attack, action string) (*armed, *playv1.Encounter) {
	t.Helper()
	a, e, label := creatureFight(t, true, monster, false)
	res := a.mustAttack(t, a.master, e, label, attack, "Toren", d20(19))
	a.mustDamage(t, a.master, e, res.GetPendingDamage().GetId(), typedDamage(3))
	if _, err := a.settle(t, a.master, e, res.GetPendingDamage().GetId(), true); err != nil {
		t.Fatalf("apply the damage: %v", err)
	}
	offers := ridersOfKind(a.get(t, a.master), playv1.HitRiderKind_HIT_RIDER_KIND_CREATURE)
	if len(offers) != 1 || offers[0].GetActionKey() != action {
		t.Fatalf("creature offers = %v, want the rider of %s", offers, action)
	}
	a.h.roller.queue(1)
	after, err := a.useRider(t, a.master, e, offers[0].GetId(), playv1.HitRiderChoice_HIT_RIDER_CHOICE_APPLY)
	if err != nil {
		t.Fatalf("UseHitRider(apply) error = %v", err)
	}
	if !hasCondition(after, t, "Toren", poisonedKey) {
		t.Fatalf("Toren's conditions = %v, want poisoned", byLabel(t, after, "Toren").GetConditions())
	}
	return a, e
}

// stingToren has a pseudodragon sting Toren: poisoned for 1 hour.
func stingToren(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	return biteToren(t, "monster:pseudodragon", "basic:1", "monster:pseudodragon#sting")
}

// keptEffect is Toren's effect of the condition outside a combat, as the master reads it, with its name.
func (a *armed) keptEffect(t *testing.T, key, name string) *playv1.CharacterEffect {
	t.Helper()
	res, err := a.master.lasting.ListCharacterEffects(t.Context(), connect.NewRequest(&playv1.ListCharacterEffectsRequest{CampaignId: a.campaignID}))
	if err != nil {
		t.Fatalf("ListCharacterEffects() error = %v", err)
	}
	i := slices.IndexFunc(res.Msg.GetEffects(), func(f *playv1.CharacterEffect) bool { return f.GetSourceKey() == key })
	if i < 0 {
		t.Fatalf("effects after the fight = %v, want %s", res.Msg.GetEffects(), key)
	}
	f := res.Msg.GetEffects()[i]
	if f.GetSourceNamePt() != name || f.GetCharacterId() != a.toren.GetId() {
		t.Errorf("the kept effect = %v, want Toren's %s", f, name)
	}
	return f
}

// endByHand has the master end the effect outside a combat.
func (a *armed) endByHand(t *testing.T, f *playv1.CharacterEffect) {
	t.Helper()
	if _, err := a.master.lasting.EndLastingEffect(t.Context(), connect.NewRequest(&playv1.EndLastingEffectRequest{
		CampaignId: a.campaignID, IdempotencyKey: newKey(), EffectId: f.GetId(), Scope: playv1.EffectEndScope_EFFECT_END_SCOPE_THIS,
	})); err != nil {
		t.Fatalf("EndLastingEffect() error = %v", err)
	}
	if n := a.effectRows(t, a.toren.GetId(), f.GetSourceKey()); n != 0 {
		t.Errorf("%d rows after the master ends it, want none", n)
	}
}

func TestAPoisonOfAnHourStaysAfterTheFightUntilTheMasterEndsIt(t *testing.T) {
	t.Parallel()
	a, e := stingToren(t)
	if got := byLabel(t, a.get(t, a.caio), "Toren").GetConditionSources(); len(got) != 0 {
		t.Errorf("Toren's player reads the sources %v in the fight, want none", got)
	}
	a.endCombat(t, e)
	kept := a.keptEffect(t, poisonedKey, "Envenenado")
	next := a.begin(t, a.monsterSetup(t, true))
	if !hasCondition(next, t, "Toren", poisonedKey) {
		t.Errorf("the next fight's conditions = %v, want poisoned", byLabel(t, next, "Toren").GetConditions())
	}
	a.endCombat(t, next)
	if n := a.effectRows(t, a.toren.GetId(), poisonedKey); n != 1 {
		t.Fatalf("%d poison rows after the next fight, want 1", n)
	}
	a.endByHand(t, kept)
}

func TestAPoisonThatOnlyACureEndsStaysAfterTheFight(t *testing.T) {
	t.Parallel()
	a, e := biteToren(t, "monster:death-dog", "basic:0", "monster:death-dog#bite")
	a.endCombat(t, e)
	a.keptEffect(t, poisonedKey, "Envenenado")
}

func TestAPetrifiedCharacterStaysPetrifiedAfterTheFight(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	e := a.closeFight(t)
	a.setConditions(t, e, "Toren", "condition:petrified")
	a.endCombat(t, e)
	a.endByHand(t, a.keptEffect(t, "condition:petrified", "Petrificado"))
}

func TestARestraintThatEndsWithTheHoldGoesWithTheFight(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	p := r.trap(t, "Rede", 8, 7, func(s *mapsv1.TrapSpec) {
		s.Trigger = rulesv1.TrapTrigger_TRAP_TRIGGER_MANUAL
		s.Effect = &rulesv1.TrapEffect{
			Targets:    rulesv1.TrapTargets_TRAP_TARGETS_MANUAL,
			Conditions: []*rulesv1.TrapCondition{{ConditionKey: "condition:restrained", DurationPt: "até se soltar"}},
		}
	})
	e := r.fight(t)
	r.prick(t, p)
	r.endCombat(t, e)
	if n := r.effectRows(t, r.toren.GetId(), "condition:restrained"); n != 0 {
		t.Errorf("%d restraint rows after the fight, want none", n)
	}
}

func TestAPoisonTheMasterTakesOffInTheFightDoesNotStay(t *testing.T) {
	t.Parallel()
	a, e := stingToren(t)
	a.setConditions(t, e, "Toren")
	a.setConditions(t, e, "Toren", poisonedKey) // marked again by hand: no time is told for it
	a.endCombat(t, e)
	if n := a.effectRows(t, a.toren.GetId(), poisonedKey); n != 0 {
		t.Errorf("%d poison rows after the fight, want none", n)
	}
}

// needle is a manual trap that poisons who fails a Constitution save, for the time told.
func (r *trapRig) needle(t *testing.T, duration string) *mapsv1.MapPoint {
	t.Helper()
	return r.trap(t, "Agulha", 8, 7, func(s *mapsv1.TrapSpec) {
		s.Trigger = rulesv1.TrapTrigger_TRAP_TRIGGER_MANUAL
		s.Effect = &rulesv1.TrapEffect{Targets: rulesv1.TrapTargets_TRAP_TARGETS_MANUAL, Save: &rulesv1.TrapSaveEffect{
			Ability: rulesv1.Ability_ABILITY_CONSTITUTION, Dc: 15, AppliesTo: rulesv1.TrapSaveApplies_TRAP_SAVE_APPLIES_CAUGHT,
			OnFail: &rulesv1.TrapOnFail{Condition: &rulesv1.TrapCondition{ConditionKey: poisonedKey, DurationPt: duration}},
			OnPass: rulesv1.TrapPassOutcome_TRAP_PASS_OUTCOME_NONE,
		}}
	})
}

func (r *trapRig) prick(t *testing.T, p *mapsv1.MapPoint) {
	t.Helper()
	r.h.roller.queue(1)
	if _, err := r.fireByHand(t, p, r.id(t, "Toren")); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
}

func TestATrapsPoisonStaysAfterTheFightOnlyWhenItLastsMoreThanAMinute(t *testing.T) {
	t.Parallel()
	for duration, want := range map[string]int{"1 hora": 1, "10 minutos": 1, "1 minuto": 0, "": 0} {
		t.Run(duration, func(t *testing.T) {
			t.Parallel()
			r := newTrapRig(t)
			p := r.needle(t, duration)
			e := r.fight(t)
			r.prick(t, p)
			r.endCombat(t, e)
			if n := r.effectRows(t, r.toren.GetId(), poisonedKey); n != want {
				t.Errorf("%d poison rows after the fight, want %d", n, want)
			}
		})
	}
}

func TestTheUndoOfATrapLeavesNoPoisonBehind(t *testing.T) {
	t.Parallel()
	for name, had := range map[string]bool{"first poison": false, "already poisoned": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newTrapRig(t)
			p := r.needle(t, "1 hora")
			e := r.fight(t)
			if had {
				r.setConditions(t, e, "Toren", poisonedKey)
			}
			r.prick(t, p)
			if err := r.undo(t, r.master, e, lastUndoable(t, r.armed)); err != nil {
				t.Fatalf("UndoLastAction() error = %v", err)
			}
			r.endCombat(t, e)
			if n := r.effectRows(t, r.toren.GetId(), poisonedKey); n != 0 {
				t.Errorf("%d poison rows after the fight, want none", n)
			}
		})
	}
}

func TestAConcentrationNobodyHoldsEndsWithTheFight(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	e := a.goblinFight(t)
	a.catalogEffect(t, e, "spell:hold-person", "Toren", "Duende")
	a.endCombat(t, e)
	if n := a.effectRows(t, a.toren.GetId(), "spell:hold-person"); n != 0 {
		t.Errorf("%d rows of the monster's spell after the fight, want none", n)
	}
}

func TestAnOldConcentrationNobodyHoldsEndsWithARestAndAHeldOneStays(t *testing.T) {
	t.Parallel()
	a := blessedAndOut(t)
	a.storeEffect(t, a.toren.GetId(), "spell:entangle", true)
	a.endCombat(t, a.closeFight(t))
	a.wantBlessRows(t, "after another fight", 1)
	if n := a.effectRows(t, a.toren.GetId(), "spell:entangle"); n != 0 {
		t.Errorf("%d rows of the old spell after a fight, want none", n)
	}
	a.storeEffect(t, a.toren.GetId(), "spell:entangle", true)
	shortRest(t, a)
	if n := a.effectRows(t, a.toren.GetId(), "spell:entangle"); n != 0 {
		t.Errorf("%d rows of the old spell after a short rest, want none", n)
	}
}
