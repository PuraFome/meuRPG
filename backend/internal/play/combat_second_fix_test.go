package play

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	maplink "github.com/PuraFome/meuRPG/backend/internal/maps/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
	"github.com/PuraFome/meuRPG/backend/internal/rules/vision"
)

// The second creature of a weapon cantrip (#868) where the line, the take-out, the reroll rules and the fog meet.

// vultoFight is Toren (caio) on the goblin with the cantrip and a second enemy, Vulto, beside it, both shown.
func vultoFight(t *testing.T, h weaponHero) (*armed, *playv1.Encounter, string) {
	t.Helper()
	a := weaponCantripParty(t, h)
	vulto := a.npcSheet(t, "Vulto", &charactersv1.FullSheet{
		BaseScores: abilities(10, 14, 12, 10, 10), RaceKey: "race:human", Classes: []*charactersv1.ClassLevel{classLevel("class:wizard", 3, "")},
	})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}, {CharacterId: vulto}}, npcRolls: []int{3, 2},
		players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		reveal:  []string{"Goblin", "Vulto"},
		at:      map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Vulto": {5, 3}, "Pensantus": {10, 3}, "Brisa": {8, 8}},
	})
	id := a.id(t, "Vulto")
	return a, e, id
}

func (a *armed) hideSet(t *testing.T, e *playv1.Encounter, id string, hidden bool) {
	t.Helper()
	if _, err := a.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: id, IdempotencyKey: newKey(), Hidden: hidden,
	})); err != nil {
		t.Fatalf("SetCombatantHidden(%v) error = %v", hidden, err)
	}
}

// secondOfDelta is the second creature of the attack's line in the answer to a page that holds the log up to base.
func (a *armed) secondOfDelta(t *testing.T, u *user, e *playv1.Encounter, base int64) (second *playv1.CombatLogSecondCreature, sent bool, res *playv1.ListCombatLogResponse) {
	t.Helper()
	res = a.since(t, u, e, base)
	for _, r := range res.GetRounds() {
		for _, en := range r.GetEntries() {
			if en.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_ATTACK {
				second, sent = en.GetSecondCreature(), true
			}
		}
	}
	return second, sent, res
}

// A page that is open loses the second creature's part when the master hides it, gets it back when it is shown, and keeps it when
// the master takes it out of the fight (#1909).
func TestHidingOrRemovingTheSecondCreatureReachesAnOpenLog(t *testing.T) {
	t.Parallel()
	a, e, vulto := vultoFight(t, secondWizard())
	hit := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15))
	a.h.roller.queue(3, 4, 5)
	a.mustDamage(t, a.caio, e, hit.GetPendingDamage().GetId(), second(vulto))
	step := func(when string, change func(), has bool) {
		t.Helper()
		base := a.log(t, a.bia, e).GetLastSeq()
		change()
		two, sent, res := a.secondOfDelta(t, a.bia, e, base)
		if !res.GetFull() || !sent || (two != nil) != has {
			t.Errorf("after %s: another player's delta is full %v, sends the line %v, second creature %v; want the whole log, second %v", when, res.GetFull(), sent, two, has)
		}
		if a.attackLineOf(t, a.master, e).GetSecondCreature() == nil {
			t.Errorf("after %s the master lost the second creature", when)
		}
	}
	step("the hide", func() { a.hideSet(t, e, vulto, true) }, false)
	step("the reveal", func() { a.hideSet(t, e, vulto, false) }, true)
	step("the removal", func() {
		if _, err := a.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
			CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: vulto, IdempotencyKey: newKey(),
		})); err != nil {
			t.Fatalf("RemoveCombatant() error = %v", err)
		}
	}, true)
}

// takeOutFight is a rogue's cantrip on Pensantus with Brisa as the second creature, both players' characters, the damage
// rolled with Sneak Attack. It gives the hit's pending damage and the second's.
func takeOutFight(t *testing.T) (a *armed, e *playv1.Encounter, id, two string) {
	t.Helper()
	rogue := weaponHero{classes: []*charactersv1.ClassLevel{{ClassKey: "class:rogue", Level: 4}, {ClassKey: "class:wizard", Level: 1}}, weapons: []string{"equipment:dagger"}, second: true}
	a, e = weaponDuel(t, rogue, 1)
	a.moveTo(t, e, "Pensantus", 3, 4)
	a.moveTo(t, e, "Brisa", 3, 5)
	hit := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Pensantus", d20(15))
	id = hit.GetPendingDamage().GetId()
	res := a.mustDamage(t, a.caio, e, id, func(r *playv1.RollDamageRequest) {
		extrasMarked([]*playv1.SelectedExtra{{Key: "sneak-attack"}},
			&playv1.TypedPart{DamageType: groupPiercing, Sum: 5}, &playv1.TypedPart{PartKey: emberKey, Sum: 1}, &playv1.TypedPart{PartKey: "second", Sum: 1})(r)
		r.SecondTargetId = a.id(t, "Brisa")
	})
	return a, e, id, res.GetCastPendingDamages()[0].GetId()
}

// A table's rule that rolls damage dice again covers the second creature's die too, with one use for the whole roll, and the
// line shows the die it rolled again.
func TestARerollRuleOnDamageRollsTheSecondDiceAgain(t *testing.T) {
	t.Parallel()
	a := weaponCantripParty(t, secondWizard())
	a.giveFeat(t, a.toren, a.rerollFeat(t, rerollEffects()...))
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3},
		players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		reveal:  []string{"Goblin"},
		at:      map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {4, 4}, "Brisa": {8, 8}},
	})
	uses := func() int32 { left, _ := poolOf(a.vitals(t, a.toren), rerollUses); return left }
	hit := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15))
	a.h.roller.queue(3, 5, 1, 7) // the hit's two dice stand; the second creature's 1 is rolled again
	res := a.mustDamage(t, a.caio, e, hit.GetPendingDamage().GetId(), second(a.id(t, "Pensantus")))
	if got := res.GetCastPendingDamages(); len(got) != 1 || got[0].GetAmount() != 10 {
		t.Errorf("the second damage = %v, want 7 + 3", got)
	}
	if got := uses(); got != 1 {
		t.Errorf("uses left = %d, want 1 of 2", got)
	}
	want := []*playv1.Reroll{{Index: 0, From: 1, To: 7}}
	got := a.attackLineOf(t, a.caio, e).GetSecondCreature().GetDamage().GetRoll().GetRerolled()
	if len(got) != 1 || got[0].GetIndex() != 0 || got[0].GetFrom() != 1 || got[0].GetTo() != 7 || got[0].GetSourceKey() == "" {
		t.Errorf("the line's reroll of the second die = %v, want %v with its source", got, want)
	}
}

// squareHidden is the sight of a fog map where one player does not see one square.
type squareHidden struct {
	maplink.CombatSight
	users  []string
	viewer string
	hidden grid.Square
}

func (s squareHidden) Users() []string                                     { return s.users }
func (s squareHidden) Sees(u string, q grid.Square) bool                   { return u != s.viewer || q != s.hidden }
func (s squareHidden) CanSee(grid.Square, vision.Senses, grid.Square) bool { return true }
func (s squareHidden) KnownTerrain(context.Context, pgx.Tx, string) (grid.Terrain, error) {
	return grid.Terrain{}, nil
}

// Under the fog, a player who did not see the second creature when it was rolled has no second creature, though the master
// never hid it and they see the target.
func TestAPlayerWhoNeverSawTheSecondCreatureReadsNone(t *testing.T) {
	t.Parallel()
	a, e, vulto := vultoFight(t, secondWizard())
	a.h.svc.fog = fogOf{FogSource: a.h.svc.fog, sight: squareHidden{users: []string{a.caio.id, a.ana.id, a.bia.id}, viewer: a.bia.id, hidden: grid.Square{Col: 5, Row: 3}}}
	hit := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15))
	a.h.roller.queue(3, 4, 5)
	a.mustDamage(t, a.caio, e, hit.GetPendingDamage().GetId(), second(vulto))
	if got := a.attackLineOf(t, a.bia, e); got.GetSecondCreature() != nil || got.GetTargetLabel() != "Goblin" {
		t.Errorf("the player who never saw Vulto reads %v, want the attack with no second creature", got)
	}
	for who, u := range map[string]*user{"the attacker's player": a.caio, "the master": a.master} {
		if got := a.attackLineOf(t, u, e).GetSecondCreature().GetTargetLabel(); got != "Vulto" {
			t.Errorf("%s reads the second creature %q, want Vulto", who, got)
		}
	}
}

// A weapon cantrip's pending damage is named by its spell, for who rolls it and for the master: the master's card has
// no line of the attack to read it from when the hit adds no part of its own.
func TestAWeaponCantripsPendingDamageNamesItsSpell(t *testing.T) {
	t.Parallel()
	a, e, _ := vultoFight(t, secondWizard())
	hit := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15))
	if got := hit.GetPendingDamage().GetActionNamePt(); got != "Lâmina de Brasa" {
		t.Errorf("the roller's pending damage is named %q, want the spell", got)
	}
	open := a.mustOptions(t, a.master, e, "Toren").GetPendingDamages()
	if len(open) != 1 || open[0].GetActionNamePt() != "Lâmina de Brasa" {
		t.Errorf("the master's pending damages = %v, want one named by the spell", open)
	}
}
