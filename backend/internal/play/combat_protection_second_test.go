package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/reaction"
)

// TestAUsedProtectionClosesTheOtherProtectionOfTheAttack: Reator and Dara, two shield-bearers beside Toren, are both asked
// about the Goblin's attack. Once Reator uses the style, Dara's window closes by itself (the roll takes one disadvantage) and
// the held attack is rolled.
func TestAUsedProtectionClosesTheOtherProtectionOfTheAttack(t *testing.T) {
	t.Parallel()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = newShieldBearer(t, a, a.ana, "Reator")
		a.bri = newShieldBearer(t, a, a.bia, "Dara")
	})
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{3},
		players:  map[string]int32{"Toren": 18, "Reator": 10, "Dara": 1},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Reator": protectorAdjacent, "Dara": {3, 4}},
	})
	e = a.passTo(t, e, "Goblin")
	a.mustAttack(t, a.master, e, "Goblin", sword, "Toren", d20(15))
	first := a.protectionWindow(t)
	if first == nil || a.windowOf(t, a.bia, playv1.ReactionKind_REACTION_KIND_PROTECTION) == nil {
		t.Fatalf("windows = %v, want Protection asked of Reator and of Dara", a.windows(t, a.master))
	}
	a.h.roller.queue(4) // the second d20
	res := a.mustAnswer(t, a.ana, e, first.GetId(), useAnswer(0))
	if n := len(res.GetEncounter().GetReactionWindows()); n != 0 {
		t.Errorf("windows left: %d", n)
	}
	var status, reason string
	if err := a.h.pool.QueryRow(t.Context(), `SELECT status, COALESCE(closed_reason, '') FROM reaction_windows WHERE kind = $1 AND id <> $2`,
		string(reaction.ProtectionKind), first.GetId()).Scan(&status, &reason); err != nil {
		t.Fatalf("read Dara's window: %v", err)
	}
	if status != windowClosed || reason != string(reaction.ReasonTriggerGone) {
		t.Errorf("Dara's window = %s (%s), want closed (%s)", status, reason, reaction.ReasonTriggerGone)
	}
	if byLabel(t, res.GetEncounter(), "Dara").GetReactionUsed() {
		t.Error("Dara's reaction was spent")
	}
}

// newShieldBearer creates u's character with the Protection style in the campaign of a.
func newShieldBearer(t *testing.T, a *armed, u *user, name string) *charactersv1.Character {
	t.Helper()
	res, err := u.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, Name: name, Sheet: protector().sheet(),
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(%s) error = %v", name, err)
	}
	return res.Msg.GetCharacter()
}
