package combat

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// An attack that a table creature adds beside its base's takes the whole action (#1914): the base's Multiattack and it
// close each other, and the Multiattack still makes its two attacks.
func TestAnAddedAttackOfATableCreatureTakesTheWholeAction(t *testing.T) {
	t.Parallel()
	srd, err := rules.LoadSRD()
	if err != nil {
		t.Fatal(err)
	}
	const key = "creature:torre-de-guarda@mesa"
	c, err := srd.With(rules.Overlay{Revision: 1, Creatures: []rules.TableCreature{{
		TableEntry: rules.TableEntry{Key: key, NamePT: "Torre de Guarda"}, BaseKey: "monster:animated-armor",
		Attacks: []rules.TableCreatureAttack{{NamePT: "Raio", RangeFt: 120, DiceCount: 1, DiceSides: 10, DamageType: "damage-type:force"}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := c.MonsterDerived(key)
	if !ok {
		t.Fatal("no table creature")
	}
	const slam, ray = key + "#slam", key + "#raio"
	free, off := Option{Enabled: true}, Option{Reason: &Reason{Code: ReasonActionUsed}}
	for name, tc := range map[string]struct {
		turn      TurnState
		slam, ray Option
		left      int
	}{
		"nothing spent":                {TurnState{}, free, free, 2},
		"the first of the two":         {TurnState{ActionUsed: true, AttacksMade: 1, LastAttackKey: slam}, free, off, 1},
		"both of the Multiattack":      {TurnState{ActionUsed: true, AttacksMade: 2, LastAttackKey: slam}, Option{Reason: &Reason{Code: ReasonAttacksUsed}}, off, 0},
		"a step of the Multiattack":    {TurnState{ActionUsed: true, LastAttackKey: RoutineAttackKey}, free, off, 2},
		"the added attack":             {TurnState{ActionUsed: true, LastAttackKey: ray}, off, off, 0},
		"the action spent on the rest": {TurnState{ActionUsed: true}, off, off, 0},
	} {
		opts := Options(d, tc.turn, Usage{})
		got := map[string]Option{}
		for _, a := range opts.Attacks {
			got[a.Attack.Key] = a.Option
		}
		wantOption(t, name+": slam", got[slam], tc.slam)
		wantOption(t, name+": ray", got[ray], tc.ray)
		if opts.Economy.AttacksLeft != tc.left {
			t.Errorf("%s: attacks left = %d, want %d", name, opts.Economy.AttacksLeft, tc.left)
		}
	}
	for _, a := range d.Attacks {
		if got, want := a.WholeAction(), a.Key == ray; got != want {
			t.Errorf("%s takes the whole action = %v, want %v", a.Key, got, want)
		}
	}
}

func wantOption(t *testing.T, what string, got, want Option) {
	t.Helper()
	if got.Enabled != want.Enabled || (want.Reason != nil && (got.Reason == nil || got.Reason.Code != want.Reason.Code)) {
		t.Errorf("%s = %+v (%+v), want %+v (%+v)", what, got, got.Reason, want, want.Reason)
	}
}
