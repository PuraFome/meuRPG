package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// What standing beside gives in an attack's mode, and what each viewer reads of
// it (RN-10, RN-25).

var (
	sourcePack    = playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_PACK_TACTICS
	sourceHostile = playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_HOSTILE_NEARBY
	sourceProne   = playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_PRONE_TARGET
	sourcePalsy   = playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_PARALYZED_TARGET
	sourceOther   = playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_OTHER_SOURCE
)

// modeRead is the mode and the sources of an attack, as the target's entry or the roll says it.
type modeRead interface {
	GetSources() []*playv1.AdvantageSource
	GetCriticalOnHit() bool
}

// wantMode checks the mode and the kinds of the sources of the entry and of the roll made with it.
func wantMode(t *testing.T, what string, mode playv1.RollMode, m modeRead, want playv1.RollMode, kinds ...playv1.AdvantageSourceKind) {
	t.Helper()
	got := []playv1.AdvantageSourceKind{}
	for _, s := range m.GetSources() {
		got = append(got, s.GetKind())
	}
	if mode != want || !slices.Equal(got, append([]playv1.AdvantageSourceKind{}, kinds...)) {
		t.Errorf("%s: mode %v, sources %v; want %v, %v", what, mode, got, want, kinds)
	}
}

// wantAttackMode reads the target in the options of u, then rolls the attack, and checks both.
func (a *armed) wantAttackMode(t *testing.T, u *user, e *playv1.Encounter, attacker, key, target string, want playv1.RollMode, kinds ...playv1.AdvantageSourceKind) *playv1.AttackRoll {
	t.Helper()
	tg := targetOf(a.mustOptions(t, u, e, attacker), key, target)
	wantMode(t, "the options", tg.GetRollMode(), tg, want, kinds...)
	a.h.roller.queue(8, 9)
	roll := a.mustAttack(t, u, e, attacker, key, target, inAppRoll).GetRoll()
	wantMode(t, "the roll", roll.GetMode(), roll, want, kinds...)
	return roll
}

// wolfPair is a combat without a map with two wolves, the first on turn.
func wolfPair(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newBesideParty(t)
	e := a.monsterSetup(t, true)
	a.h.roller.queue(20, 19)
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) { r.CreatureKey, r.Count, r.Hidden = wolfCreature, 2, new(bool) })
	a.begin(t, a.get(t, a.master))
	e = a.passTo(t, e, "Lobo 1")
	return a, e
}

func TestBeside_PackTacticsNeedsTheAllyBesideTheTarget(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		beside, incapacitated bool
		mode                  playv1.RollMode
		kinds                 []playv1.AdvantageSourceKind
	}{
		"nobody beside":         {mode: rolledNormal},
		"the other wolf beside": {beside: true, mode: rolledAdvantage, kinds: []playv1.AdvantageSourceKind{sourcePack}},
		"an incapacitated one":  {beside: true, incapacitated: true, mode: rolledNormal},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := wolfPair(t)
			if tc.beside {
				a.mustBeside(t, e, "Toren", "Lobo 2")
			}
			if tc.incapacitated {
				a.setConditions(t, e, "Lobo 2", "condition:incapacitated")
			}
			a.wantAttackMode(t, a.master, e, "Lobo 1", sword, "Toren", tc.mode, tc.kinds...)
		})
	}
}

// A bow with a hostile creature beside the shooter has disadvantage.
func TestBeside_AHostileBesideTheShooter(t *testing.T) {
	t.Parallel()
	a := newBesideParty(t)
	e := a.theatreCasters(t, 1)
	a.passTo(t, e, "Toren")
	a.mustBeside(t, e, "Toren", "Goblin")
	a.wantAttackMode(t, a.caio, e, "Toren", longbowKey, "Capitão Goblin", rolledDisadvantage, sourceHostile)
}

// A prone or paralyzed target beside the archer is within 5 ft of him; one that
// is not beside him is at a distance nobody knows.
func TestBeside_AProneOrParalyzedTargetOfABow(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		beside     bool
		conditions []string
		mode       playv1.RollMode
		kinds      []playv1.AdvantageSourceKind
		critical   bool
	}{
		"prone, beside": {
			beside: true, conditions: []string{"condition:prone", "condition:incapacitated"},
			mode: rolledAdvantage, kinds: []playv1.AdvantageSourceKind{sourceProne},
		},
		// A bow with nothing said is in reach, which is past 5 ft for the prone rule.
		"prone, not beside": {
			conditions: []string{"condition:prone", "condition:incapacitated"},
			mode:       rolledDisadvantage, kinds: []playv1.AdvantageSourceKind{sourceProne},
		},
		"paralyzed, beside": {
			beside: true, conditions: []string{"condition:paralyzed"},
			mode: rolledAdvantage, kinds: []playv1.AdvantageSourceKind{sourcePalsy}, critical: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := besideFight(t)
			a.setConditions(t, e, "Goblin", tc.conditions...)
			if tc.beside {
				a.mustBeside(t, e, "Toren", "Goblin")
			}
			if tg := targetOf(a.mustOptions(t, a.caio, e, "Toren"), longbowKey, "Goblin"); tg.GetCriticalOnHit() != tc.critical {
				t.Errorf("critical_on_hit of the target = %v, want %v", tg.GetCriticalOnHit(), tc.critical)
			}
			roll := a.wantAttackMode(t, a.caio, e, "Toren", longbowKey, "Goblin", tc.mode, tc.kinds...)
			if got := roll.GetOutcome() == playv1.AttackOutcome_ATTACK_OUTCOME_CRITICAL_HIT; got != tc.critical {
				t.Errorf("the hit is critical = %v, want %v", got, tc.critical)
			}
		})
	}
}

// hiddenBeside is a combat without a map with the Goblin seen and the Capitão
// hidden.
func hiddenBeside(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newBesideParty(t)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}, {CharacterId: a.capitao.GetId()}}, npcRolls: []int{3, 2},
		players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1}, reveal: []string{"Goblin"}, theatre: true,
	})
	return a, e
}

// A player reads who is beside his own character, only those he sees, nothing on
// the others and never what is new; leaving, he reads the same.
func TestBeside_APlayerReadsOnlyHisOwn(t *testing.T) {
	t.Parallel()
	a, e := hiddenBeside(t)
	a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(2))
	a.mustBeside(t, e, "Toren", "Goblin", "Capitão Goblin")
	a.wantBeside(t, "the master", map[string][]string{"Toren": {"Goblin", "Capitão Goblin"}})
	if got := a.newBesideOf(t, a.master, "Toren"); !slices.Equal(got, []string{"Goblin"}) {
		t.Errorf("the master's beside_new_ids = %v, want the Goblin", got)
	}
	a.wantPlayerBeside(t, a.caio, "Toren", "Goblin")
	a.wantPlayerBeside(t, a.ana, "")
	key := newKey()
	for _, when := range []string{"the movement", "the retry"} {
		res, err := a.spend(t, a.caio, e, "Toren", 5, key)
		if err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if got := a.labelsOf(t, res.GetLeftIds()); !slices.Equal(got, []string{"Goblin"}) {
			t.Errorf("%s: left_ids = %v, want the Goblin alone", when, got)
		}
	}
}

// wantPlayerBeside checks every combatant u reads: own is the one with a list ("" for none).
func (a *armed) wantPlayerBeside(t *testing.T, u *user, own string, want ...string) {
	t.Helper()
	for _, c := range a.get(t, u).GetCombatants() {
		expect := []string{}
		if c.GetLabel() == own {
			expect = want
		}
		if got := a.labelsOf(t, c.GetBesideIds()); !slices.Equal(got, expect) {
			t.Errorf("a player reads beside %s = %v, want %v", c.GetLabel(), got, expect)
		}
		if len(c.GetBesideNewIds()) != 0 {
			t.Errorf("a player reads beside_new_ids on %s", c.GetLabel())
		}
	}
}

func TestBeside_AHiddenHostileIsAnUnnamedSource(t *testing.T) {
	t.Parallel()
	a, e := hiddenBeside(t)
	a.mustBeside(t, e, "Toren", "Capitão Goblin")
	master := targetOf(a.mustOptions(t, a.master, e, "Toren"), longbowKey, "Goblin")
	wantMode(t, "the master's options", master.GetRollMode(), master, rolledDisadvantage, sourceHostile)
	opts := a.mustOptions(t, a.caio, e, "Toren")
	tg := targetOf(opts, longbowKey, "Goblin")
	wantMode(t, "the player's options", tg.GetRollMode(), tg, rolledDisadvantage, sourceOther)
	a.h.roller.queue(8, 9)
	res := a.mustAttack(t, a.caio, e, "Toren", longbowKey, "Goblin", inAppRoll)
	wantMode(t, "the player's roll", res.GetRoll().GetMode(), res.GetRoll(), rolledDisadvantage, sourceOther)
	for _, s := range append(tg.GetSources(), res.GetRoll().GetSources()...) {
		if !strings.Contains(s.GetTextPt(), "Outra fonte") || strings.ContainsAny(s.GetTextPt(), "0123456789") { // canary-ok: a fixed short label, with no id or timestamp in it
			t.Errorf("the source reads %q, want \"Outra fonte\" with no number", s.GetTextPt())
		}
	}
	for what, js := range map[string]string{"the options": protojson.Format(opts), "the answer": protojson.Format(res)} {
		if strings.Contains(js, "Capitão") || strings.Contains(js, a.id(t, "Capitão Goblin")) {
			t.Errorf("a player reads %s with the hidden creature in it", what)
		}
	}
}

// The druid's player reads the pairs of each creature she plays.
func TestBeside_APlayerReadsHisCreatures(t *testing.T) {
	t.Parallel()
	a, e, _ := conjured(t, wolfCreature)
	var pack []string
	for _, c := range a.get(t, a.master).GetCombatants() {
		if strings.HasPrefix(c.GetLabel(), "Lobo") {
			pack = append(pack, c.GetLabel())
		}
	}
	if len(pack) != 2 {
		t.Fatalf("wolves = %v, want two", pack)
	}
	a.mustBeside(t, e, banditLabel, pack...)
	a.wantBeside(t, "the master", map[string][]string{banditLabel: pack})
	for _, wolf := range pack {
		if got := a.besideOf(t, a.bia, wolf); !slices.Equal(got, []string{banditLabel}) {
			t.Errorf("the druid's player reads beside %s = %v, want the bandit", wolf, got)
		}
		if got := a.besideOf(t, a.caio, wolf); len(got) != 0 {
			t.Errorf("Toren's player reads beside %s = %v, want none", wolf, got)
		}
	}
	if got := a.besideOf(t, a.bia, banditLabel); len(got) != 0 {
		t.Errorf("the druid's player reads beside the bandit = %v, want none", got)
	}
}

// On a map the squares say who is beside whom: nothing is read and the list is refused.
func TestBeside_NothingOnAMap(t *testing.T) {
	t.Parallel()
	a := newBesideParty(t)
	e := a.threeAndAGoblin(t)
	res := a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(2))
	if res.GetNowBeside() {
		t.Error("now_beside = true on a map")
	}
	for _, c := range a.get(t, a.master).GetCombatants() {
		if len(c.GetBesideIds()) != 0 || len(c.GetBesideNewIds()) != 0 {
			t.Errorf("%s reads beside on a map", c.GetLabel())
		}
	}
	_, err := a.setBeside(t, a.master, e, "Goblin", nil, "Toren")
	wantCode(t, "a list on a map", err, connect.CodeInvalidArgument)
	_, err = a.setBeside(t, a.master, e, "Goblin", nil)
	wantCode(t, "an empty list on a map", err, connect.CodeInvalidArgument)
}
