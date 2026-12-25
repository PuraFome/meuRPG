package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// What the distance taken does to who stands beside whom.

func TestDistance_TheMarksFollowTheDistanceTaken(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		key            string
		master, marked bool
		distance       playv1.AttackDistance
		confirm        []playv1.MasterRule
		want           bool // beside after the attack
	}{
		"the master says beside of a bow":            {key: longbowKey, master: true, distance: farBeside, want: true},
		"the master says beside of a glaive":         {key: glaiveKey, master: true, distance: farBeside, want: true},
		"a player says beside of a thrown weapon":    {key: daggerKey, distance: farBeside, want: true},
		"a glaive with nothing said":                 {key: glaiveKey},
		"a glaive in reach":                          {key: glaiveKey, distance: farInReach},
		"a thrown weapon in reach":                   {key: daggerKey, distance: farInReach},
		"the master says in reach of a marked pair":  {key: longbowKey, master: true, marked: true, distance: farInReach},
		"the master says long of a marked pair":      {key: longbowKey, master: true, marked: true, distance: farLong},
		"the master says beyond of a marked pair":    {key: longbowKey, master: true, marked: true, distance: farBeyond, confirm: []playv1.MasterRule{ruleReach}},
		"the master says nothing of a marked pair":   {key: longbowKey, master: true, marked: true, want: true},
		"a player says in reach of a marked pair":    {key: longbowKey, marked: true, distance: farInReach, want: true},
		"a player says long of a marked pair":        {key: longbowKey, marked: true, distance: farLong, want: true},
		"a player says in reach of a thrown, marked": {key: daggerKey, marked: true, distance: farInReach, want: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := distanceFight(t)
			if tc.marked {
				a.mustBeside(t, e, "Toren", "Goblin")
			}
			res := a.mustAttack(t, a.who(tc.master, "Toren"), e, "Toren", tc.key, "Goblin", confirmingAttack(far(tc.distance, inAppRoll), tc.confirm))
			beside := map[string][]string{"Toren": {}, "Goblin": {}}
			if tc.want {
				beside = map[string][]string{"Toren": {"Goblin"}, "Goblin": {"Toren"}}
			}
			a.wantBeside(t, "after the attack", beside)
			if got := res.GetNowBeside(); got != (tc.want && !tc.marked) {
				t.Errorf("now_beside = %v, want %v", got, tc.want && !tc.marked)
			}
		})
	}
}

func TestDistance_TheUndoPutsBackThePairAChoiceTookOff(t *testing.T) {
	t.Parallel()
	a, e := distanceFight(t)
	a.mustBeside(t, e, "Toren", "Goblin")
	a.mustAttack(t, a.master, e, "Toren", longbowKey, "Goblin", far(farInReach, inAppRoll))
	a.wantBeside(t, "after the attack", map[string][]string{"Toren": {}, "Goblin": {}})
	a.undoLast(t, e)
	a.wantBeside(t, "after the undo", map[string][]string{"Toren": {"Goblin"}, "Goblin": {"Toren"}})
}
