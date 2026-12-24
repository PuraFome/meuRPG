package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A creature of the master's that drops to 0 hit points has no word said of it, however the change that dropped it ran: its
// pairs are out of the count while it is defeated, and there when it stands again.

// heal gives a combatant that is not a player's some hit points back.
func (a *armed) heal(t *testing.T, e *playv1.Encounter, label string) {
	t.Helper()
	if _, err := a.adjustHP(t, e, label, func(r *playv1.AdjustCombatantHitPointsRequest) {
		r.Change = &playv1.AdjustCombatantHitPointsRequest_Heal{Heal: 5}
	}); err != nil {
		t.Fatalf("AdjustCombatantHitPoints(heal %s) error = %v", label, err)
	}
}

// fallsSaid are the kinds of the events that say the combatant fell.
func (a *armed) fallsSaid(t *testing.T, id string) []string {
	t.Helper()
	rows, err := a.h.pool.Query(t.Context(), `SELECT kind FROM session_events WHERE payload->'beside'->'fell' @> jsonb_build_array($1::STRING)`, id)
	if err != nil {
		t.Fatalf("read the events that say a fall: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var kind string
		if err := rows.Scan(&kind); err != nil {
			t.Fatalf("read the events that say a fall: %v", err)
		}
		out = append(out, kind)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the events that say a fall: %v", err)
	}
	return out
}

// heldAgainstBardo is a fight where Pipo, of the race given, has an attack on the Goblin held for the Cutting Words of
// Bardo, who stands beside Pipo.
func heldAgainstBardo(t *testing.T, race string, face int32) (*armed, *playv1.Encounter, string) {
	t.Helper()
	var bardo *charactersv1.Character
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Pipo", "class:fighter", race, 2, scores16(), []string{battleaxe}, nil)
		bardo = enemyBard(t, a, "Bardo")
	})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: bardo.GetId()}, {CharacterId: a.goblin.GetId()}}, npcRolls: []int{3, 2},
		players: map[string]int32{"Pipo": 20}, reveal: []string{"Bardo", "Goblin"}, theatre: true,
	})
	a.mustBeside(t, e, "Bardo", "Pipo")
	id := a.id(t, "Bardo")
	if _, err := a.attack(t, a.caio, e, "Pipo", battleaxe, "Goblin", d20(face)); err != nil {
		t.Fatalf("RollAttack() error = %v", err)
	}
	return a, e, id
}

// The change that drops the bard releases the held attack, which stops to ask about the halfling's natural 1.
func TestBeside_ACreatureDroppedAsTheReleasedAttackAsksKeepsItsPairs(t *testing.T) {
	t.Parallel()
	a, e, bardo := heldAgainstBardo(t, "race:halfling", 1)
	if _, err := a.adjustHP(t, e, "Bardo", damageHP(999)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	if byLabel(t, a.get(t, a.caio), "Pipo").GetHeldRollOffer() == nil {
		t.Fatal("the replayed attack asks nothing")
	}
	if said := a.fallsSaid(t, bardo); len(said) != 0 {
		t.Errorf("the events that say the bard fell = %v, want none", said)
	}
	a.wantBeside(t, "with the bard at 0", map[string][]string{"Pipo": {}})
	a.heal(t, e, "Bardo")
	a.wantBeside(t, "after the fall and the heal", map[string][]string{"Pipo": {"Bardo"}})
}

// The same change with a replay that resolves puts its own pair on beside the bard's.
func TestBeside_ACreatureDroppedAsTheReleasedAttackResolvesKeepsItsPairs(t *testing.T) {
	t.Parallel()
	a, e, bardo := heldAgainstBardo(t, "race:human", 15)
	if _, err := a.adjustHP(t, e, "Bardo", damageHP(999)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	if said := a.fallsSaid(t, bardo); len(said) != 0 {
		t.Errorf("the events that say the bard fell = %v, want none", said)
	}
	a.heal(t, e, "Bardo")
	a.wantBeside(t, "after the fall and the heal", map[string][]string{"Pipo": {"Bardo", "Goblin"}})
}

// Removing the combatant whose turn it is passes the turn, and the next one burns at the start of its own and falls (a creature's).
func TestBeside_ACreatureDroppedAtTheStartOfTheTurnARemovalPassesKeepsItsPairs(t *testing.T) {
	t.Parallel()
	a := newBesideParty(t)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId(), Count: 2}}, npcRolls: []int{15, 12},
		players: map[string]int32{"Toren": 20, "Pensantus": 2, "Brisa": 1}, reveal: []string{"Goblin 1", "Goblin 2"}, theatre: true,
	})
	a.mustBeside(t, e, "Goblin 2", "Toren")
	a.passTo(t, e, "Goblin 1")
	if _, err := a.adjustHP(t, e, "Goblin 2", damageHP(6)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	a.mustAddEffect(t, e, "effect:web-fire", []string{"Goblin 2"}, nil)
	a.h.roller.queue(4, 4)
	a.removeFromCombat(t, e, "Goblin 1")
	if hp, _, _ := a.hp(t, "Goblin 2"); hp != 0 {
		t.Fatalf("Goblin 2 has %d hit points after the turn passed, want 0", hp)
	}
	a.heal(t, e, "Goblin 2")
	a.wantBeside(t, "after the fall and the heal", map[string][]string{"Toren": {"Goblin 2"}})
}

// Ending a concentration dismisses the conjured creature whose turn it is, and the bandit after it burns and falls.
func TestBeside_ACreatureDroppedAtTheStartOfTheTurnADismissalPassesKeepsItsPairs(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	e := a.banditFight(t, plan{players: map[string]int32{"Pensantus": 20, "Sálvia": 15, "Toren": 12}, theatre: true})
	e = a.toSalvia(t, e)
	res := a.mustCast(t, a.bia, e, "Sálvia", conjureAnimals, slotOfLevel(3), nil, func(r *playv1.CastSpellRequest) {
		r.Roll = &playv1.CastSpellRequest_D20Face{D20Face: 3} // after Toren, before the bandit
		r.Summon = &playv1.SummonChoice{Option: 1, CreatureKeys: []string{wolfCreature, wolfCreature}}
	})
	e = a.toTurnOf(t, e, byLabelID(t, a.get(t, a.master), res.GetSummonedCombatantIds()[0]))
	a.mustBeside(t, e, banditLabel, "Toren")
	hp, _, _ := a.hp(t, banditLabel)
	if _, err := a.adjustHP(t, e, banditLabel, damageHP(hp-1)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	a.mustAddEffect(t, e, "effect:web-fire", []string{banditLabel}, nil)
	a.h.roller.queue(4, 4)
	if _, err := a.master.combat.SetCombatantConditions(t.Context(), connect.NewRequest(&playv1.SetCombatantConditionsRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Sálvia"), IdempotencyKey: newKey(), EndConcentration: true,
	})); err != nil {
		t.Fatalf("SetCombatantConditions() error = %v", err)
	}
	if now, _, _ := a.hp(t, banditLabel); now != 0 {
		t.Fatalf("the bandit has %d hit points after the turn passed, want 0", now)
	}
	a.heal(t, e, banditLabel)
	a.wantBeside(t, "after the fall and the heal", map[string][]string{"Toren": {banditLabel}})
}

// The master's correction of a bard's hit points releases the damage held for its Cutting Words: the bard's pairs go.
func TestBeside_AFallByVitalsThatReleasesAHeldDamageIsSaid(t *testing.T) {
	t.Parallel()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = bardFor(t, a, a.ana, "Reator")
	})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3},
		players: map[string]int32{"Toren": 18, "Reator": 10}, reveal: []string{"Goblin"}, theatre: true,
	})
	e = a.passTo(t, e, "Goblin")
	tb := &twoBards{a: a, e: e, roller: "Goblin"}
	a.mustBeside(t, e, "Goblin", "Reator")
	a.mustAttack(t, a.master, e, "Goblin", sword, "Toren", d20(19))
	tb.cut(t, a.ana, passAnswer)
	pending := a.firstPending(t)
	a.mustDamage(t, a.master, e, pending, typedDamage(6))
	if a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS) == nil {
		t.Fatal("the damage is not held for the bard")
	}
	a.correct(t, a.pens, func(r *playv1.AdjustCharacterVitalsRequest) { r.HitPointsCurrent = new(int32(0)) })
	if status, amount := a.pendingOf(t, pending); amount != 8 {
		t.Fatalf("the pending damage = %s for %d, want the released 8", status, amount)
	}
	// The fall is the correction's: the damage it released says none of its own.
	if said, want := a.fallsSaid(t, a.id(t, "Reator")), []string{"beside_set"}; !slices.Equal(said, want) {
		t.Errorf("the events that say the bard fell = %v, want %v", said, want)
	}
	a.wantBeside(t, "with the bard at 0 hit points", map[string][]string{"Goblin": {"Toren"}})
}

// The master's correction ends the concentration behind the saving throw a turn waited for: the turn passes outside any change to the combat,
// and the Goblin burns at the start of its own and falls.
func TestBeside_ACreatureDroppedAtTheStartOfTheTurnACorrectionPassesKeepsItsPairs(t *testing.T) {
	t.Parallel()
	a := fighterTable(t, "")
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{10},
		players: map[string]int32{"Toren": 18, "Pensantus": 2, "Brisa": 1}, reveal: []string{"Goblin"}, theatre: true,
	})
	a.mustBeside(t, e, "Goblin", "Brisa")
	rounds := a.rounds(t, 10, "Toren")
	a.mustAddEffect(t, e, holdPerson, []string{"Toren"}, func(r *playv1.AddLastingEffectRequest) {
		rounds(r)
		r.CasterId, r.Concentration = a.id(t, "Pensantus"), new(true)
	})
	if _, err := a.endTurnRaw(t, a.master, e, true); err != nil {
		t.Fatalf("EndTurn() error = %v", err)
	}
	if a.windowOf(t, a.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) == nil {
		t.Fatal("Toren's save is not asked")
	}
	hp, _, _ := a.hp(t, "Goblin")
	if _, err := a.adjustHP(t, e, "Goblin", damageHP(hp-1)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	a.mustAddEffect(t, e, "effect:web-fire", []string{"Goblin"}, nil)
	a.h.roller.queue(4, 4)
	a.correct(t, a.pens, func(r *playv1.AdjustCharacterVitalsRequest) { r.HitPointsCurrent = new(int32(0)) })
	if now, _, _ := a.hp(t, "Goblin"); now != 0 {
		t.Fatalf("the Goblin has %d hit points after the turn passed, want 0", now)
	}
	a.heal(t, e, "Goblin")
	a.wantBeside(t, "after the fall and the heal", map[string][]string{"Brisa": {"Goblin"}})
}
