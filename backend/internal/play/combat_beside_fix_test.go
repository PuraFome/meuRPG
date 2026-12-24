package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/undotest"
)

// Taking a part of a group's damage out takes the damage's roll back, and the fall it said with it.
func TestBeside_TheTakeOutOfADamagePartGivesThePairsBack(t *testing.T) {
	t.Parallel()
	g := newGroupHit(t, 20)
	g.a.wantBeside(t, "with the target at 0 hit points", map[string][]string{"Toren": {}})
	if _, err := g.takeOut(t, "sneak-attack", "x"); err != nil {
		t.Fatalf("RemoveDamagePart() error = %v", err)
	}
	g.a.wantBeside(t, "after the take-out", map[string][]string{"Toren": {g.shrub}})
}

// The list of a defeated combatant is refused, an empty one too.
func TestBeside_TheListOfADefeatedCombatantIsRefused(t *testing.T) {
	t.Parallel()
	a, e := besideFight(t)
	if _, err := a.adjustHP(t, e, "Goblin", damageHP(20)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints: %v", err)
	}
	_, err := a.setBeside(t, a.master, e, "Goblin", nil)
	wantCode(t, "an empty list on a defeated combatant", err, connect.CodeInvalidArgument)
	_, err = a.setBeside(t, a.master, e, "Goblin", nil, "Toren")
	wantCode(t, "a list on a defeated combatant", err, connect.CodeInvalidArgument)
}

// packAllyFight is a creature a player plays attacking the bandit, with a hidden creature of the party's side that
// stands beside the bandit or not.
func packAllyFight(t *testing.T, allyBeside bool) (a *armed, e *playv1.Encounter, wolf string) {
	t.Helper()
	a, e, wolf = conjured(t, wolfCreature)
	res := a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Hidden = "monster:goblin", 1, new(true)
	})
	ally := byLabelID(t, a.get(t, a.master), res.GetCombatantIds()[0])
	if _, err := a.master.combat.SetCombatantSide(t.Context(), connect.NewRequest(&playv1.SetCombatantSideRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, ally), IdempotencyKey: newKey(), Side: playv1.CombatantSide_COMBATANT_SIDE_PARTY,
	})); err != nil {
		t.Fatalf("SetCombatantSide() error = %v", err)
	}
	beside := []string{}
	if allyBeside {
		beside = []string{ally}
	}
	a.mustBeside(t, e, banditLabel, beside...)
	return a, e, wolf
}

// What a player reads of their creature's attack is the same with the hidden ally beside the target or not,
// but for the mode and its line, "Outra fonte" (RN-10).
func TestBeside_AHiddenAllyOfPackTacticsChangesOnlyTheMode(t *testing.T) {
	t.Parallel()
	read := func(allyBeside bool) (rest []string, mode playv1.RollMode, sources []*playv1.AdvantageSource) {
		a, e, wolf := packAllyFight(t, allyBeside)
		names := &undoWatch{a: a, names: undotest.NewNames()}
		opts := a.mustOptions(t, a.bia, e, wolf)
		if len(opts.GetAttackTargets()) == 0 {
			t.Fatal("no attack to read")
		}
		a.h.roller.queue(8, 8)
		res := a.mustAttack(t, a.bia, e, wolf, opts.GetAttackTargets()[0].GetAttackKey(), banditLabel, inAppRoll)
		for _, part := range []struct {
			section string
			m       proto.Message
		}{{"encounter", a.get(t, a.bia)}, {"options", opts}, {"answer", res}, {"log", a.log(t, a.bia, e)}} {
			rest = append(rest, names.protoLines(t, part.section, part.m)...)
		}
		rest = slices.DeleteFunc(rest, func(l string) bool {
			return slices.ContainsFunc([]string{"ollMode", ".roll.mode", "uggestedMode", ".sources", "d20.diceCount", "d20.faces", "attackRoll.diceCount", "attackRoll.faces"}, func(k string) bool { return strings.Contains(l, k) })
		})
		slices.Sort(rest)
		return rest, res.GetRoll().GetMode(), res.GetRoll().GetSources()
	}
	without, plain, none := read(false)
	with, mode, sources := read(true)
	if d := difference(without, with); len(d) != 0 {
		t.Errorf("the player's answers differ beside the mode:\n%s", strings.Join(d, "\n"))
	}
	if plain != rolledNormal || len(none) != 0 || mode != rolledAdvantage || len(sources) != 1 || sources[0].GetKind() != sourceOther {
		t.Errorf("modes %v %v and %v %v; want normal with none, advantage from %v", plain, none, mode, sources, sourceOther)
	}
}
