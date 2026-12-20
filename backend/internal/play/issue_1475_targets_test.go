package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// #1475: every ranged or touch target of a player's spell without an attack roll and without an area can be marked beyond
// reach in a fight without a map, the darts of Magic Missile and the second target of Twinned Spell (SRD 5.1, Twinned
// Spell: the second creature must be within range) included. These tests need the database (MEURPG_TEST_DATABASE_URL).

// Magic Missile (120 ft) with a dart target marked beyond reach is refused and the slot stays.
func TestIssue1475_ADartTargetMarkedBeyondReachIsRefused(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.theatreCasters(t, 2)
	targets := []*playv1.SpellTarget{darts(a, t, "Goblin 1", 2), darts(a, t, "Goblin 2", 1)}
	seamMarkBeyondReach(t, targets[1])
	_, err := a.cast(t, a.ana, e, "Pensantus", magicMissileSpell, slotOfLevel(1), targets, noCastRoll)
	a.wantOutOfReachNothingSpent(t, err, a.pens, 1)
}

// The same darts with no mark are accepted.
func TestIssue1475_UnmarkedDartTargetsAreAcceptedWithoutAMap(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.theatreCasters(t, 2)
	a.mustCast(t, a.ana, e, "Pensantus", magicMissileSpell, slotOfLevel(1),
		[]*playv1.SpellTarget{darts(a, t, "Goblin 1", 2), darts(a, t, "Goblin 2", 1)}, noCastRoll)
}

// A twinned Hold Person whose second target is marked beyond reach is refused, and neither the slot nor the points are spent.
func TestIssue1475_ATwinnedSecondTargetMarkedBeyondReachIsRefused(t *testing.T) {
	t.Parallel()
	a := newResourceTable(t)
	e := a.theatreSorcerer(t)
	_, err := a.castWith(t, a.ana, e, "Nael", holdPerson, slotOfLevel(2), a.at(t, "Goblin"),
		&playv1.MetamagicChoice{Key: rules.MetamagicTwinned, TargetIds: []string{a.id(t, "Capitão Goblin")}, BeyondReach: true})
	wantEncounterBlocked(t, err, blockedOutOfReach)
	v := a.vitalsOfCharacter(t, a.pens)
	if left, _ := poolOf(v, rules.SorceryPointsKey); left != 5 {
		t.Errorf("sorcery points left = %d after the refusal, want 5", left)
	}
	if _, used, _ := slotsOf(v, 2); used != 0 {
		t.Errorf("slots of level 2 used = %d after the refusal, want 0", used)
	}
}

// The same cast with the second target unmarked is accepted.
func TestIssue1475_AnUnmarkedTwinnedSecondTargetIsAcceptedWithoutAMap(t *testing.T) {
	t.Parallel()
	a := newResourceTable(t)
	e := a.theatreSorcerer(t)
	if _, err := a.castWith(t, a.ana, e, "Nael", holdPerson, slotOfLevel(2), a.at(t, "Goblin"),
		&playv1.MetamagicChoice{Key: rules.MetamagicTwinned, TargetIds: []string{a.id(t, "Capitão Goblin")}}); err != nil {
		t.Errorf("CastSpell(twinned, unmarked) error = %v, want none", err)
	}
}

// theatreSorcerer starts the combat of newResourceTable without a map, Nael first, the goblin and the Capitão revealed.
func (a *armed) theatreSorcerer(t *testing.T) *playv1.Encounter {
	t.Helper()
	return a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}, {CharacterId: a.capitao.GetId()}},
		npcRolls: []int{3, 2}, players: map[string]int32{"Nael": 20, "Tavo": 14, "Orla": 10},
		reveal: []string{"Goblin", "Capitão Goblin"}, theatre: true,
	})
}
