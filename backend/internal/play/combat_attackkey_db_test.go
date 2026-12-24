package play

import (
	"strings"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// An added attack of a creature of the table has a long key (#1034): the longest name of a creature and of its attack
// make one past 150 characters, which the attack, the damage it opens and a request for a mode all hold. These tests
// need the database (MEURPG_TEST_DATABASE_URL).

// longCreature makes a creature of the table with the longest name, whose own attack has the longest name too, and
// answers the key of the creature and of the attack.
func longCreature(t *testing.T, a *armed) (creature, attack string) {
	t.Helper()
	name := strings.Repeat("b", rules.MaxNameRunes)
	res, err := a.master.table.CreateTableEntry(t.Context(), connect.NewRequest(&rulesv1.CreateTableEntryRequest{
		CampaignId: a.campaignID, Body: &rulesv1.CreateTableEntryRequest_TableCreature{TableCreature: &rulesv1.TableCreature{
			NamePt: strings.Repeat("a", rules.MaxNameRunes), BaseKey: "monster:tarrasque",
			Attacks: []*rulesv1.TableCreatureAttack{{NamePt: name, Melee: true, DiceCount: 1, DiceSides: 6, DamageType: "damage-type:slashing"}},
		}},
	}))
	if err != nil {
		t.Fatalf("CreateTableEntry(creature) error = %v", err)
	}
	creature = res.Msg.GetEntry().GetKey()
	attack = creature + "#" + name
	if len(attack) < 150 {
		t.Fatalf("the key %q has %d characters, want the longest", attack, len(attack))
	}
	return creature, attack
}

// The NPC of the creature attacks with its own attack, which the sheet could not write: the hit opens its damage.
func TestLongAttackKey_AHitOpensItsDamage(t *testing.T) {
	t.Parallel()
	party := newCastingParty(t)
	creature, key := longCreature(t, party)
	a, e, who := creatureFightOf(t, party, true, creature, false)
	if pending := a.hitFor(t, a.master, e, who, key, "Toren"); pending.GetAttackKey() != key {
		t.Errorf("the pending damage's key = %q, want %q", pending.GetAttackKey(), key)
	}
}

// The player who owns the creature asks for a mode on the same attack: the request is kept.
func TestLongAttackKey_APlayerAsksForAMode(t *testing.T) {
	t.Parallel()
	a := newCastingParty(t)
	creature, key := longCreature(t, a)
	a.give(t, a.toren, creature, "Grum")
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{1},
		players: map[string]int32{"Toren": 10, "Pensantus": 5, "Brisa": 1, "Grum": 15}, reveal: []string{"Goblin"}, theatre: true,
	})
	e = a.passTo(t, e, "Grum")
	req, err := a.requestMode(t, a.caio, e, "Grum", key, "Goblin", playv1.RollMode_ROLL_MODE_ADVANTAGE, "flanqueando")
	if err != nil || req.GetAttackKey() != key {
		t.Errorf("RequestRollMode() = %v, %v, want the request with the key", req, err)
	}
}
