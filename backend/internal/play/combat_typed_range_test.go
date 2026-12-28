package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The ranges the master types on an NPC's attack, in a fight. This test needs the database
// (MEURPG_TEST_DATABASE_URL).

// typedArcher is a basic NPC with a longbow ("basic:0", 150/600 ft), a shortbow of 60/150 ft
// ("basic:1") and a halberd of 10 ft with no long range ("basic:2").
func typedArcher(t *testing.T, a *armed) *charactersv1.Character {
	t.Helper()
	attack := func(name string, rangeFt, longFt int32) *charactersv1.BasicAttack {
		return &charactersv1.BasicAttack{
			Name: name, AttackBonus: 4, DamageDiceCount: 1, DamageDiceSides: 8,
			DamageType: charactersv1.DamageType_DAMAGE_TYPE_PIERCING, RangeFt: rangeFt, LongRangeFt: longFt,
		}
	}
	res, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_MINION, Name: "Arqueiro",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Basic{Basic: &charactersv1.BasicSheet{
			HitPointsMax: 11, ArmorClass: 13, SpeedFt: 30,
			Attacks: []*charactersv1.BasicAttack{attack("Arco longo", 150, 600), attack("Arco curto", 60, 150), attack("Alabarda", 10, 0)},
		}}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(Arqueiro) error = %v", err)
	}
	return res.Msg.GetCharacter()
}

// wantTarget checks the archer's target of an attack: its distance, that it is in reach, and whether it has the source.
func wantTarget(t *testing.T, o *playv1.GetTurnOptionsResponse, key, label string, distFt int32, kind playv1.AdvantageSourceKind, has bool) {
	t.Helper()
	tg := targetOf(o, key, label)
	if tg == nil || tg.GetDistanceFt() != distFt || tg.GetTooFar() || hasSource(tg, kind) != has {
		t.Errorf("%s on %s = %v, want %d ft away, in reach, %v = %v", key, label, tg, distFt, kind, has)
	}
}

func (a *armed) place(t *testing.T, e *playv1.Encounter, label string, col, row int32) {
	t.Helper()
	if _, err := a.master.combat.MoveCombatant(t.Context(), connect.NewRequest(&playv1.MoveCombatantRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, label), IdempotencyKey: newKey(), Col: col, Row: row,
	})); err != nil {
		t.Fatalf("MoveCombatant(%s) error = %v", label, err)
	}
}

// Issue #1870: a typed reach of 10 ft has no disadvantage beside an enemy, a typed long range gives
// disadvantage past the normal range and none up to it, and a typed longbow hits 60 ft away.
func TestIssue1870_TheTypedRangesOfAnNPCsAttackAreUsedInTheFight(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	archer := typedArcher(t, a)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: archer.GetId()}}, npcRolls: []int{20}, reveal: []string{"Arqueiro"},
		players: map[string]int32{"Toren": 4, "Pensantus": 3, "Brisa": 2},
		at:      map[string][2]int32{"Arqueiro": {2, 5}, "Pensantus": {3, 5}, "Brisa": {4, 5}, "Toren": {14, 5}},
	})

	// Pensantus is beside the archer: the shortbow has the disadvantage for it, the halberd at 10 ft does not.
	opts := a.mustOptions(t, a.master, e, "Arqueiro")
	wantTarget(t, opts, "basic:1", "Brisa", 10, playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_HOSTILE_NEARBY, true)
	wantTarget(t, opts, "basic:2", "Brisa", 10, playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_HOSTILE_NEARBY, false)

	// Nobody beside the archer: Toren 60 ft away, Brisa 65 ft away.
	a.place(t, e, "Pensantus", 2, 9)
	a.place(t, e, "Brisa", 15, 5)
	opts = a.mustOptions(t, a.master, a.get(t, a.master), "Arqueiro")
	wantTarget(t, opts, "basic:1", "Toren", 60, playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_LONG_RANGE, false)
	wantTarget(t, opts, "basic:1", "Brisa", 65, playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_LONG_RANGE, true)

	hit := a.mustAttack(t, a.master, a.get(t, a.master), "Arqueiro", "basic:0", "Toren", d20(15))
	if hit.GetRoll().GetOutcome() != playv1.AttackOutcome_ATTACK_OUTCOME_HIT {
		t.Errorf("the longbow at 60 ft = %v, want a hit", hit.GetRoll())
	}
}
