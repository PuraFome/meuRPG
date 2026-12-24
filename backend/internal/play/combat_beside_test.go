package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// Who stands beside whom in a combat without a map (RN-25): what an attack from
// beside, the master's list, a movement and a fall leave, what it gives in an
// attack's mode and what each viewer reads of it (RN-10). These tests need the
// database (MEURPG_TEST_DATABASE_URL).

const (
	longbowKey         = "equipment:longbow"
	inflictWounds      = "spell:inflict-wounds"
	coverNone          = playv1.CoverDegree_COVER_DEGREE_NONE
	rolledNormal       = playv1.RollMode_ROLL_MODE_NORMAL
	rolledAdvantage    = playv1.RollMode_ROLL_MODE_ADVANTAGE
	rolledDisadvantage = playv1.RollMode_ROLL_MODE_DISADVANTAGE
)

// newBesideParty is the casting party with a melee weapon, a thrown one and a bow
// for Toren, a touch cantrip for Pensantus and a touch spell for Brisa.
func newBesideParty(t *testing.T) *armed {
	t.Helper()
	return newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5,
			&rulesv1.AbilityScores{Strength: 16, Dexterity: 14, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8},
			[]string{battleaxe, daggerKey, longbowKey}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8},
			nil, []string{fireBolt, shockingGrasp}, []string{magicMissileSpell}, []string{magicMissileSpell})
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 16, Constitution: 14, Intelligence: 10, Wisdom: 16, Charisma: 8},
			[]string{maceKey}, []string{sacredFlame}, nil, []string{inflictWounds, guidingBolt})
	})
}

// besideFight is theatreThree on the party above: Toren first, then Pensantus, the
// Goblin and Brisa.
func besideFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newBesideParty(t)
	e := a.theatreThree(t)
	return a, e
}

// setBeside is the master's list of who stands beside a combatant, by labels.
func (a *armed) setBeside(t *testing.T, u *user, e *playv1.Encounter, label string, edit func(*playv1.SetCombatantCoverRequest), beside ...string) (*playv1.SetCombatantCoverResponse, error) {
	t.Helper()
	req := &playv1.SetCombatantCoverRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, label), IdempotencyKey: newKey(), Cover: coverNone, SetBeside: true,
	}
	for _, l := range beside {
		req.BesideIds = append(req.BesideIds, a.id(t, l))
	}
	if edit != nil {
		edit(req)
	}
	res, err := u.combat.SetCombatantCover(t.Context(), connect.NewRequest(req))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func (a *armed) mustBeside(t *testing.T, e *playv1.Encounter, label string, beside ...string) {
	t.Helper()
	if _, err := a.setBeside(t, a.master, e, label, nil, beside...); err != nil {
		t.Fatalf("SetCombatantCover(%s beside %v) error = %v", label, beside, err)
	}
}

// labelsOf turns combatant ids into the labels the master reads, keeping the order.
func (a *armed) labelsOf(t *testing.T, ids []string) []string {
	t.Helper()
	m := a.get(t, a.master)
	out := []string{}
	for _, id := range ids {
		out = append(out, byLabelID(t, m, id))
	}
	return out
}

// besideOf is the labels of who u reads beside the combatant.
func (a *armed) besideOf(t *testing.T, u *user, label string) []string {
	t.Helper()
	return a.labelsOf(t, byLabel(t, a.get(t, u), label).GetBesideIds())
}

func (a *armed) newBesideOf(t *testing.T, u *user, label string) []string {
	t.Helper()
	return a.labelsOf(t, byLabel(t, a.get(t, u), label).GetBesideNewIds())
}

// wantBeside checks the master's list of each combatant of want.
func (a *armed) wantBeside(t *testing.T, when string, want map[string][]string) {
	t.Helper()
	for label, beside := range want {
		if got := a.besideOf(t, a.master, label); !slices.Equal(got, beside) {
			t.Errorf("%s: beside %s = %v, want %v", when, label, got, beside)
		}
	}
}

// keyed is a typed d20 with the key given, for a retry.
func keyed(face int32, key string) func(*playv1.RollAttackRequest) {
	return func(r *playv1.RollAttackRequest) {
		d20(face)(r)
		r.IdempotencyKey = key
	}
}

func TestBeside_AMeleeAttackPutsThePairOn(t *testing.T) {
	t.Parallel()
	for name, face := range map[string]int32{"a hit": 15, "a miss": 2} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			meleeAttackPutsThePairOn(t, face)
		})
	}
}

// meleeAttackPutsThePairOn is one melee attack that rolls face, retried, and what stays after it.
func meleeAttackPutsThePairOn(t *testing.T, face int32) {
	t.Helper()
	a, e := besideFight(t)
	key := newKey()
	first := a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", keyed(face, key))
	if !first.GetNowBeside() {
		t.Error("now_beside = false on the first attack, want true")
	}
	again := a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", keyed(face, key))
	if !again.GetNowBeside() {
		t.Error("now_beside = false on the retry, want the first answer")
	}
	a.wantBeside(t, "after the attack", map[string][]string{"Toren": {"Goblin"}, "Goblin": {"Toren"}})
	for label, want := range map[string]string{"Toren": "Goblin", "Goblin": "Toren"} {
		if got := a.newBesideOf(t, a.master, label); !slices.Equal(got, []string{want}) {
			t.Errorf("beside_new_ids of %s = %v, want %s", label, got, want)
		}
	}
	if tg := targetOf(a.mustOptions(t, a.caio, e, "Toren"), battleaxe, "Goblin"); !tg.GetBeside() {
		t.Errorf("the Goblin as a target = %v, want beside", tg)
	}
	if id := first.GetPendingDamage().GetId(); id != "" {
		a.mustDamage(t, a.caio, e, id, typedDamage(1))
	}
	if second := a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(2)); second.GetNowBeside() {
		t.Error("now_beside = true on a pair already on, want false")
	}
	a.mustEndTurn(t, a.caio, e)
	a.wantBeside(t, "after the turn", map[string][]string{"Toren": {"Goblin"}})
	if got := a.newBesideOf(t, a.master, "Toren"); len(got) != 0 {
		t.Errorf("beside_new_ids after the turn = %v, want none", got)
	}
}

// A battleaxe and a dagger (a thrown weapon is in melee without a map) put the
// pair on; a bow does not.
func TestBeside_OnlyAMeleeWeaponPutsThePairOn(t *testing.T) {
	t.Parallel()
	for name, key := range map[string]string{"a battleaxe": battleaxe, "a dagger": daggerKey} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := besideFight(t)
			if a.mustAttack(t, a.caio, e, "Toren", longbowKey, "Goblin", d20(2)).GetNowBeside() {
				t.Error("now_beside = true after a bow")
			}
			a.wantBeside(t, "after a bow", map[string][]string{"Toren": {}, "Goblin": {}})
			if !a.mustAttack(t, a.caio, e, "Toren", key, "Goblin", d20(2)).GetNowBeside() {
				t.Errorf("now_beside = false after %s, want true", key)
			}
			a.wantBeside(t, "after "+name, map[string][]string{"Toren": {"Goblin"}, "Goblin": {"Toren"}})
		})
	}
}

func TestBeside_AnAttackOnTheSameSideMakesNoPair(t *testing.T) {
	t.Parallel()
	a, e := besideFight(t)
	if a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Brisa", d20(2)).GetNowBeside() {
		t.Error("now_beside = true on an ally")
	}
	a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(2))
	a.wantBeside(t, "after both", map[string][]string{"Toren": {"Goblin"}, "Brisa": {}})
}

// An opportunity attack and a reaction by hand put nothing on; the attack of the
// next turn, the same weapon, does.
func TestBeside_AnOpportunityAttackPutsNothingOn(t *testing.T) {
	t.Parallel()
	a, e := besideFight(t)
	if _, err := a.attackAs(t, a.master, e, "Goblin", sword, "Pensantus", d20(2), true); err != nil {
		t.Fatalf("the master's reaction by hand: %v", err)
	}
	a.passTo(t, e, "Goblin")
	offer := a.mustOffer(t, e, "Goblin", "Toren").GetOpportunityOfferId()
	res, err := a.attackWithOffer(t, a.caio, e, "Toren", battleaxe, "Goblin", offer, d20(2))
	if err != nil {
		t.Fatalf("the opportunity attack: %v", err)
	}
	if res.GetNowBeside() {
		t.Error("now_beside = true on an opportunity attack")
	}
	a.wantBeside(t, "after the reactions", map[string][]string{"Toren": {}, "Goblin": {}, "Pensantus": {}})
	a.passTo(t, e, "Toren")
	a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(2))
	a.wantBeside(t, "after an attack of the turn", map[string][]string{"Toren": {"Goblin"}})
}

func TestBeside_AReadiedAttackPutsThePairOn(t *testing.T) {
	t.Parallel()
	a, e := besideFight(t)
	a.mustReady(t, a.caio, a.readyAttack(t, e))
	a.mustEndTurn(t, a.master, e)
	w := a.mustFire(t, e, "Toren")
	a.mustAnswer(t, a.caio, e, w.GetId(), useTyped(2))
	a.wantBeside(t, "after the readied attack", map[string][]string{"Toren": {"Goblin"}, "Goblin": {"Toren"}})
}

// A melee touch spell attack puts the pair on, by a cantrip (an attack roll) or
// with a slot (a cast); a ranged spell attack does not.
func TestBeside_AMeleeSpellAttackPutsThePairOn(t *testing.T) {
	t.Parallel()
	cantrip := func(key string) func(*testing.T, *armed, *playv1.Encounter) {
		return func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.mustAttack(t, a.ana, e, "Pensantus", key, "Goblin", d20(2))
		}
	}
	slot := func(key string) func(*testing.T, *armed, *playv1.Encounter) {
		return func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.mustCast(t, a.bia, e, "Brisa", key, slotOfLevel(1), a.at(t, "Goblin"), besideCastD20(2))
		}
	}
	for name, tc := range map[string]struct {
		caster        string
		ranged, touch func(*testing.T, *armed, *playv1.Encounter)
	}{
		"a cantrip":    {caster: "Pensantus", ranged: cantrip(fireBolt), touch: cantrip(shockingGrasp)},
		"a slot spell": {caster: "Brisa", ranged: slot(guidingBolt), touch: slot(inflictWounds)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := besideFight(t)
			a.passTo(t, e, tc.caster)
			tc.ranged(t, a, e)
			a.wantBeside(t, "after a ranged spell attack", map[string][]string{tc.caster: {}, "Goblin": {}})
			a.passTo(t, e, "Goblin")
			a.passTo(t, e, tc.caster)
			tc.touch(t, a, e)
			a.wantBeside(t, "after a touch spell attack", map[string][]string{tc.caster: {"Goblin"}, "Goblin": {tc.caster}})
		})
	}
}

func besideCastD20(face int32) func(*playv1.CastSpellRequest) {
	return func(r *playv1.CastSpellRequest) { r.Roll = &playv1.CastSpellRequest_D20Face{D20Face: face} }
}

// besideAGoblinAndBrisa is besideFight with the Goblin beside Toren and Brisa, by
// the master's list.
func besideAGoblinAndBrisa(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a, e := besideFight(t)
	a.mustBeside(t, e, "Goblin", "Toren", "Brisa")
	a.wantBeside(t, "the setup", map[string][]string{"Goblin": {"Toren", "Brisa"}, "Toren": {"Goblin"}, "Brisa": {"Goblin"}})
	return a, e
}

func TestBeside_SpendingMovementTakesTheMoversPairsOff(t *testing.T) {
	t.Parallel()
	a, e := besideAGoblinAndBrisa(t)
	key := newKey()
	for _, when := range []string{"the movement", "the retry"} {
		res, err := a.spend(t, a.caio, e, "Toren", 5, key)
		if err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if got := a.labelsOf(t, res.GetLeftIds()); !slices.Equal(got, []string{"Goblin"}) {
			t.Errorf("%s: left_ids = %v, want the Goblin", when, got)
		}
	}
	a.wantBeside(t, "after the movement", map[string][]string{"Toren": {}, "Goblin": {"Brisa"}, "Brisa": {"Goblin"}})
}

func TestBeside_WhichMovementsTakeThePairsOff(t *testing.T) {
	t.Parallel()
	jump := func(kind playv1.JumpKind) func(t *testing.T, a *armed, e *playv1.Encounter) {
		return func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.execSQL(t, `UPDATE combatants SET jump_long_dft = 140, jump_high_dft = 50 WHERE id = $1`, a.id(t, "Toren"))
			if _, err := a.jumpSpend(t, a.caio, e, "Toren", kind, 20); err != nil {
				t.Fatalf("jump: %v", err)
			}
		}
	}
	for name, tc := range map[string]struct {
		prone bool
		move  func(t *testing.T, a *armed, e *playv1.Encounter)
		want  []string
	}{
		"a high jump keeps them":     {move: jump(playv1.JumpKind_JUMP_KIND_HIGH), want: []string{"Goblin"}},
		"a long jump takes them off": {move: jump(playv1.JumpKind_JUMP_KIND_LONG), want: []string{}},
		"a crawl takes them off":     {prone: true, move: crawlToren, want: []string{}},
		"standing up keeps them":     {prone: true, move: standUpToren, want: []string{"Goblin"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := besideFight(t)
			if tc.prone {
				a.setConditions(t, e, "Toren", "condition:prone")
			}
			a.mustBeside(t, e, "Toren", "Goblin")
			a.wantBeside(t, "the setup", map[string][]string{"Toren": {"Goblin"}})
			tc.move(t, a, e)
			a.wantBeside(t, "after it", map[string][]string{"Toren": tc.want})
		})
	}
}

func crawlToren(t *testing.T, a *armed, e *playv1.Encounter) {
	t.Helper()
	a.mustSpend(t, a.caio, e, "Toren", 5)
}

func standUpToren(t *testing.T, a *armed, e *playv1.Encounter) {
	t.Helper()
	if _, err := a.caio.combat.StandUp(t.Context(), connect.NewRequest(&playv1.StandUpRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Toren"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("StandUp() error = %v", err)
	}
}
