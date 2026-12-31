package play

import (
	"slices"
	"testing"

	campaignsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaigns/v1"
	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// The undo of a change is told to who reads the difference. On the cave with fog, Pensantus's player alone sees the
// Capitão, nobody sees Goblin 1 and everyone sees the party. The cases of the first test need the database.

// casterCave is the cave with fog, Toren a wizard with Fireball, on turn, and the NPCs on their squares.
func casterCave(t *testing.T) (*fogCave, *playv1.Encounter) {
	t.Helper()
	spells := []string{fireball}
	c := newCaveOf(t, 5, spells, func(a *armed) *charactersv1.Character {
		return a.caio.caster(t, a.campaignID, "Toren", "class:wizard", "race:human", 5,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt}, spells, spells)
	})
	f := newFogCaveWith(t, c)
	f.fight(t)
	f.stage(t)
	f.mustMove(t, f.master, "Goblin 1", 18, 7)
	e := f.get(t, f.master)
	return f, e
}

// burnsBoth has Toren cast Fireball on the Capitão and Goblin 1, both failing the save.
func (f *fogCave) burnsBoth(t *testing.T) {
	t.Helper()
	f.h.roller.queue(1, 1)
	f.mustCastArea(t, f.caio, "Toren", fireball, slotOfLevel(3), at(16, 7), nil)
}

// npcsTurn passes to Goblin 1's turn in a fight where each NPC has its own.
func npcsTurn(t *testing.T) (*fogCave, *playv1.Encounter) {
	t.Helper()
	f := newFogCave(t)
	f.fightInSeparateTurns(t)
	f.stage(t)
	e := f.passTo(t, f.get(t, f.master), "Goblin 1")
	return f, e
}

// jointCave is the cave with fog, on the turn that Toren, beside the Goblin away from the others, takes with Pensantus.
func jointCave(t *testing.T) (*fogCave, *playv1.Encounter) {
	t.Helper()
	f := newFogCave(t)
	e := f.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: f.goblins.GetId()}}, npcRolls: []int{3}, reveal: []string{"Goblin"},
		players: map[string]int32{"Toren": 18, "Pensantus": 18, "Brisa": 1},
		at:      map[string][2]int32{"Toren": {12, 12}, "Pensantus": {5, 8}, "Brisa": {4, 7}, "Goblin": {12, 13}},
	})
	if got := group(e); got != "Toren,Pensantus" && got != "Pensantus,Toren" {
		t.Fatalf("the turn is of %q, want Toren and Pensantus", got)
	}
	return f, e
}

// strikesUnseen has Goblin 1, hidden, move beside the target and hit it, and answers the pending damage.
func (f *fogCave) strikesUnseen(t *testing.T, e *playv1.Encounter, target string, col, row int32) string {
	t.Helper()
	f.mustMove(t, f.master, "Goblin 1", col, row)
	f.setHidden(t, e, "Goblin 1")
	f.h.roller.queue(3)
	roll := d20(19)
	if target == "Toren" { // a player's character does not see a hidden attacker: two d20
		roll = twoDice(19)
	}
	hit := f.mustAttack(t, f.master, e, "Goblin 1", sword, target, roll)
	f.mustDamage(t, f.master, e, hit.GetPendingDamage().GetId(), inAppDamage)
	return hit.GetPendingDamage().GetId()
}

func TestTheUndoIsToldToWhoReadsTheDifferenceOfACreature(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		told   string
		change func(t *testing.T) (*fogCave, *playv1.Encounter)
	}{
		"set to 0 by hand, one player sees it": {told: "ana", change: func(t *testing.T) (*fogCave, *playv1.Encounter) {
			t.Helper()
			f, e := casterCave(t)
			f.adjustForDC(t, e, "Capitão Goblin", newKey(), damageHP(500))
			return f, e
		}},
		"set to 0 by hand, no player sees it": {change: func(t *testing.T) (*fogCave, *playv1.Encounter) {
			t.Helper()
			f, e := casterCave(t)
			f.adjustForDC(t, e, "Goblin 1", newKey(), damageHP(500))
			return f, e
		}},
		"one roll that settled two creatures": {told: "caio ana", change: func(t *testing.T) (*fogCave, *playv1.Encounter) {
			t.Helper()
			f, e := casterCave(t)
			f.burnsBoth(t)
			f.h.roller.queue(1, 1, 1, 1, 1, 1, 1, 1)
			f.mustDamage(t, f.master, e, f.pendingOfCast(t, "Toren", "Goblin 1"), inAppDamage)
			return f, e
		}},
		"a damage of a hidden attacker on a creature in sight": {told: "ana", change: func(t *testing.T) (*fogCave, *playv1.Encounter) {
			t.Helper()
			f, e := npcsTurn(t)
			f.strikesUnseen(t, e, "Capitão Goblin", 17, 7)
			return f, e
		}},
		"an area that also showed a hidden creature": {told: "caio ana", change: func(t *testing.T) (*fogCave, *playv1.Encounter) {
			t.Helper()
			f, e := casterCave(t)
			f.setRules(t, func(r *campaignsv1.TableRules) {
				r.HiddenAreaHits = campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_REVEAL
			})
			f.setHidden(t, e, "Capitão Goblin")
			f.burnsBoth(t)
			return f, e
		}},
		"the master's reveal of a hider": {told: "caio", change: func(t *testing.T) (*fogCave, *playv1.Encounter) {
			t.Helper()
			f, e := casterCave(t)
			f.hidFrom(t, e, "Toren", "Goblin 1", false)
			if _, err := (&cx{armed: f.armed, e: e}).revealHider(t, f.master, "Toren"); err != nil {
				t.Fatalf("RevealHider() error = %v", err)
			}
			return f, e
		}},
		"an attack in a joint turn, out of the partner's sight": {told: "caio ana", change: func(t *testing.T) (*fogCave, *playv1.Encounter) {
			t.Helper()
			f, e := jointCave(t)
			f.mustAttack(t, f.master, e, "Toren", battleaxe, "Goblin", d20(2))
			return f, e
		}},
		"a character a hidden creature's damage took to 0": {told: everyPlayer, change: func(t *testing.T) (*fogCave, *playv1.Encounter) {
			t.Helper()
			f, e := npcsTurn(t)
			f.hurt(t, f.toren, 1)
			pending := f.strikesUnseen(t, e, "Toren", 7, 7)
			if _, err := f.settle(t, f.master, e, pending, true); err != nil {
				t.Fatalf("ApplyPendingDamage() error = %v", err)
			}
			return f, e
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, e := tc.change(t)
			f.wantHints(t, 1, tc.told, func() { f.mustUndo(t, e) })
		})
	}
}

// pendingOfCast is the damage of the caster's cast that waits on the target.
func (f *fogCave) pendingOfCast(t *testing.T, caster, target string) string {
	t.Helper()
	for _, p := range f.mustOptions(t, f.master, f.get(t, f.master), caster).GetPendingDamages() {
		if p.GetTargetId() == f.id(t, target) {
			return p.GetId()
		}
	}
	t.Fatalf("no damage of %s waits on %s", caster, target)
	return ""
}

// The death save counts are part of what the others read where the table shows them.
func TestTheDeathSaveCountsAreReadWhereTheTableShowsThem(t *testing.T) {
	t.Parallel()
	was := playdb.Combatant{ID: "character", Kind: kindPlayer, DeathFailures: 1}
	is := was
	is.DeathFailures = 2
	for name, hidden := range map[string]bool{"shown": false, "hidden": true} {
		got := creatureReaders(endState{cs: []playdb.Combatant{was}, deathsHidden: hidden}, endState{cs: []playdb.Combatant{is}, deathsHidden: hidden}, nil, "")
		if read := len(got.seen) > 0; read == hidden {
			t.Errorf("counts %s: the others read a difference = %v", name, read)
		}
	}
}

// The word and the shape of a player's character are worked out from its vitals, and are part of what the others read.
func TestTheWordAndTheShapeOfACharacterAreReadByTheOthers(t *testing.T) {
	t.Parallel()
	who := playdb.Combatant{ID: "character", Kind: kindPlayer}
	up := &playv1.CharacterVitals{HitPointsMax: 20, HitPointsCurrent: 20}
	for name, other := range map[string]*playv1.CharacterVitals{
		"at 0 hit points":    {HitPointsMax: 20},
		"in a beast's shape": {HitPointsMax: 20, HitPointsCurrent: 20, WildShape: &playv1.WildShapeState{BeastKey: "monster:wolf"}},
	} {
		at := func(v *playv1.CharacterVitals) endState {
			return endState{cs: []playdb.Combatant{who}, vitals: map[string]*playv1.CharacterVitals{who.ID: v}}
		}
		if got := creatureReaders(at(up), at(other), nil, ""); len(got.seen) == 0 {
			t.Errorf("%s: the others read no difference", name)
		}
	}
}

// What a combatant has used of its turn is read by its own player, by those in a joint turn with it and by the player of a
// controlled mount's rider.
func TestWhatIsUsedOfATurnIsReadByItsPartners(t *testing.T) {
	t.Parallel()
	mount := "mount"
	was := []playdb.Combatant{
		{ID: "a", Kind: kindPlayer, TurnState: turnActing},
		{ID: "b", Kind: kindPlayer, TurnState: turnEnded},
		{ID: "c", Kind: kindPlayer, TurnState: turnIdle, MountedOnID: &mount},
		{ID: "npc", Kind: kindNPC, TurnState: turnActing},
		{ID: mount, Kind: kindNPC, TurnState: turnIdle, MountKind: mountKindControlled},
		{ID: "hidden", Kind: kindNPC, TurnState: turnIdle, Hidden: true},
	}
	for _, tc := range []struct {
		name, used string
		want       []string
	}{
		{"nothing used", "", nil},
		{"by one of a joint turn", "a", []string{"a", "b", "npc"}},
		{"by one out of the turn", "c", []string{"c"}},
		{"by an NPC in the turn", "npc", []string{"npc"}},
		{"by a controlled mount", mount, []string{"c", mount}},
		{"by a hidden creature", "hidden", nil},
	} {
		is := slices.Clone(was)
		for i := range is {
			is[i].ActionUsed = is[i].ID == tc.used
		}
		got := idsOf(turnReaders(playdb.Encounter{Status: statusActive}, endState{cs: was}, endState{cs: is}, ""))
		slices.Sort(got)
		slices.Sort(tc.want)
		if got = slices.Compact(got); !slices.Equal(got, tc.want) {
			t.Errorf("%s: the readers are the players of %v, want %v", tc.name, got, tc.want)
		}
	}
}
