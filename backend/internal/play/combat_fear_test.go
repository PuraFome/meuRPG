package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// reasonFrightened is ENCOUNTER_BLOCKED_REASON_FRIGHTENED.
const reasonFrightened = playv1.EncounterBlockedReason(167)

// glaredFight is a fight on the map where the mummy's Dreadful Glare has frightened Toren (8,5; the mummy at 10,5 and
// the Goblin at 7,5), with Toren on turn.
func glaredFight(t *testing.T) (*armed, *playv1.Encounter, string) {
	t.Helper()
	a, e, mummy := creatureFight(t, false, "monster:mummy", false)
	a.h.roller.queue(1)
	a.mustUseAction(t, a.master, e, mummy, "monster:mummy#dreadful-glare", []string{"Toren"})
	e = a.passTo(t, e, "Toren")
	return a, e, mummy
}

func (a *armed) walk(t *testing.T, u *user, e *playv1.Encounter, label string, col, row int32) error {
	t.Helper()
	_, err := u.combat.MoveCombatant(t.Context(), connect.NewRequest(&playv1.MoveCombatantRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, label), IdempotencyKey: newKey(), Col: col, Row: row,
	}))
	return err
}

// A check kept for a die says the same name when the answer settles it.
func TestAKeptCheckKeepsTheNameOfTheFear(t *testing.T) {
	t.Parallel()
	for name, fear := range map[string]combat.Fear{"seen": {Name: "Múmia"}, "not seen by the player": {Name: "Múmia", Unread: true}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			asked := checkMode{Sources: []combat.Source{{Kind: combat.SourceFrightenedCheck, Effect: combat.ModeDisadvantage, Condition: frightenedC, Fear: fear}}}
			asked.hide = func(src combat.Source) bool { return src.Fear.Unread }
			kept := asked.pinnedTo(asked.pin())
			if got := kept.Sources[0].Fear; got != fear {
				t.Errorf("the kept check reads the fear %+v, want %+v", got, fear)
			}
			if got := kept.hide(kept.Sources[0]); got != fear.Unread {
				t.Errorf("hidden = %v, want %v", got, fear.Unread)
			}
		})
	}
}

// A frightened player's character makes no willing move that ends nearer to the source it sees; a move that ends as far
// or farther is made, and the master moves it anywhere.
func TestAFrightenedPlayerDoesNotWalkNearerTheSource(t *testing.T) {
	t.Parallel()
	a, e, mummy := glaredFight(t)

	blocked := wantEncounterBlocked(t, a.walk(t, a.caio, e, "Toren", 9, 5), reasonFrightened)
	if got := blocked.GetCombatantIds(); !slices.Equal(got, []string{a.id(t, mummy), a.id(t, "Toren")}) {
		t.Errorf("the refusal names %v, want the mummy and Toren", got)
	}
	if err := a.walk(t, a.caio, e, "Toren", 8, 4); err != nil {
		t.Errorf("a move that ends as far from the mummy: %v", err)
	}
	a.put(t, "Toren", 9, 5) // the master's move is never refused
}

// The attack of a frightened creature says who it fears; a blinded one does not see the source and rolls without the
// disadvantage, and may walk toward it.
func TestAFrightenedAttackFollowsSightOfTheSource(t *testing.T) {
	t.Parallel()
	a, e, mummy := glaredFight(t)

	seen, _ := a.firstTarget(t, a.caio, e, "Toren", "Goblin")
	if texts := sourceTextsOf(seen.GetSources()); seen.GetRollMode() != playv1.RollMode_ROLL_MODE_DISADVANTAGE || !strings.Contains(texts, "Amedrontado por "+mummy) {
		t.Errorf("in sight of the mummy: mode %v, sources %q; want disadvantage, frightened by %s", seen.GetRollMode(), texts, mummy)
	}
	a.setConditions(t, e, "Toren", "condition:blinded", frightenedC)
	blind, _ := a.firstTarget(t, a.caio, e, "Toren", "Goblin")
	if texts := sourceTextsOf(blind.GetSources()); strings.Contains(texts, "Amedrontado") {
		t.Errorf("blinded: sources %q, want none of the fear", texts)
	}
	if err := a.walk(t, a.caio, e, "Toren", 9, 5); err != nil {
		t.Errorf("blinded, a move toward the mummy: %v", err)
	}
}

// A frightened condition the master marks by hand has no source: the disadvantage stays and the sentence says so.
func TestAFrightenedConditionWithNoSourceKeepsTheDisadvantage(t *testing.T) {
	t.Parallel()
	a, e, _ := creatureFight(t, false, "monster:mummy", false)
	e = a.passTo(t, e, "Toren")
	a.setConditions(t, e, "Toren", frightenedC)

	tg, _ := a.firstTarget(t, a.caio, e, "Toren", "Goblin")
	if texts := sourceTextsOf(tg.GetSources()); tg.GetRollMode() != playv1.RollMode_ROLL_MODE_DISADVANTAGE || !strings.Contains(texts, "a fonte do medo não está registrada") {
		t.Errorf("mode %v, sources %q; want disadvantage and no source recorded", tg.GetRollMode(), texts)
	}
}
