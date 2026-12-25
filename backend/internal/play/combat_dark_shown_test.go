package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// What a player expects of a roll rests only on the zones they read: those of a creature they see. A zone of one the
// master hides still counts in the mode, and the player reads "Outra fonte" for it, or nothing when it cancels (RN-10).

// hiddenZoneFight is a fight on a map without fog: Toren beside Vigia, and Oculto, whom the players do not see, far off.
func hiddenZoneFight(t *testing.T) (*cave, *playv1.Encounter) {
	t.Helper()
	c := obscureCave(t)
	e := c.start(t, plan{
		npcs: []*playv1.Participant{
			{CharacterId: c.bestiaryNPC(t, "monster:bandit", "Vigia").GetId()},
			{CharacterId: c.bestiaryNPC(t, "monster:bandit", "Oculto").GetId()},
		},
		npcRolls: []int{2, 1},
		players:  map[string]int32{"Pensantus": 20, "Toren": 15, "Brisa": 10},
		reveal:   []string{"Vigia"},
		at:       map[string][2]int32{"Toren": {6, 7}, "Vigia": {7, 7}, "Pensantus": {12, 7}, "Brisa": {3, 8}, "Oculto": {5, 8}},
	})
	e = c.passTo(t, e, "Toren")
	return c, e
}

func TestUnseen_AZoneOfAHiddenCreatureShowsOnlyTheModeItGives(t *testing.T) {
	t.Parallel()
	toren, vigia := grid.Square{Col: 6, Row: 7}, grid.Square{Col: 7, Row: 7}
	nothing := darkRead{mode: darkNormal}
	both := darkRead{darkNormal, []playv1.AdvantageSourceKind{unseenAttacker, unseenTarget}}
	for name, tc := range map[string]struct {
		spell          string
		squares        []grid.Square
		master, player darkRead
	}{
		"Darkness over the target": {
			darknessKey,
			[]grid.Square{vigia},
			darkRead{darkDis, []playv1.AdvantageSourceKind{unseenTarget}},
			darkRead{darkDis, []playv1.AdvantageSourceKind{otherSource}},
		},
		"Darkness over the attacker": {
			darknessKey,
			[]grid.Square{toren},
			darkRead{darkAdv, []playv1.AdvantageSourceKind{unseenAttacker}},
			darkRead{darkAdv, []playv1.AdvantageSourceKind{otherSource}},
		},
		"Darkness over both": {darknessKey, []grid.Square{toren, vigia}, both, nothing},
		"a cloud over both":  {fogCloudKey, []grid.Square{toren, vigia}, both, nothing},
		"no zone":            {"", nil, nothing, nothing},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, e := hiddenZoneFight(t)
			if tc.spell != "" {
				c.zoneAt(t, tc.spell, "Oculto", tc.squares...)
			}
			tg, _ := c.firstTarget(t, c.master, e, "Toren", "Vigia")
			wantSources(t, "the master", tg.GetRollMode(), tg.GetSources(), tc.master)
			c.wantOptionsAndRoll(t, c.caio, e, "Toren", "Vigia", tc.player)
		})
	}
}

// A player's character that no player has is read by what it and its target perceive, on a fog map too.
func TestUnseen_ACharacterWithNoPlayerDoesNotSeeInTheDark(t *testing.T) {
	t.Parallel()
	for target, want := range map[string]darkRead{
		"Orc":     {darkDis, []playv1.AdvantageSourceKind{unseenTarget}},
		"Bandido": {darkNormal, []playv1.AdvantageSourceKind{unseenAttacker, unseenTarget}},
	} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			c, e := darkFight(t, false)
			c.execSQL(t, `UPDATE combatants SET user_id = NULL WHERE id = $1`, c.id(t, "Toren"))
			c.wantOptionsAndRoll(t, c.master, e, "Toren", target, want)
		})
	}
}

// The master says who left whose reach: no cloud, Darkness or dark refuses an offer made by hand, on any map.
func TestUnseen_TheMastersHandOfferPassesNoSight(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		fog   bool
		spell string
	}{
		"Darkness, a map without fog": {false, darknessKey},
		"a cloud, a map without fog":  {false, fogCloudKey},
		"Darkness, a fog map":         {true, darknessKey},
		"a cloud, a fog map":          {true, fogCloudKey},
		"the dark, a fog map":         {true, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := obscureCave(t)
			if tc.fog {
				c = darkCave(t, c).cave
			}
			e := c.start(t, plan{
				npcs:     []*playv1.Participant{{CharacterId: c.bestiaryNPC(t, "monster:bandit", "Vigia").GetId()}},
				npcRolls: []int{2},
				players:  map[string]int32{"Pensantus": 20, "Toren": 15, "Brisa": 1},
				reveal:   []string{"Vigia"},
				at:       map[string][2]int32{"Toren": {6, 7}, "Pensantus": {12, 7}, "Brisa": {3, 8}, "Vigia": {7, 7}},
			})
			if tc.spell != "" {
				c.zoneAt(t, tc.spell, "Pensantus", grid.Square{Col: 6, Row: 7})
			}
			e = c.passTo(t, e, "Toren")
			c.mustOffer(t, e, "Toren", "Vigia")
			c.wantOffered(t, name, "Vigia")
		})
	}
}
