package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The mark of a weapon cantrip on a creature that is in the dark for the caster's player while another player sees it
// (#868, RN-10), and what the players' streams hear of the damage that is the master's alone. These tests need the
// database.

// markCave is a fight on the fog map where Toren has hit the Vigia by his torch's light, and it is the Vigia's turn.
// The torch is then out and each player sees by their own eyes: Toren, a human, does not see the Vigia; Pensantus, a
// gnome, does.
func markCave(t *testing.T) (*fogCave, *playv1.Encounter) {
	t.Helper()
	c := newCaveFrom(t, func(a *armed) { markHeroes(t, a, 5) })
	vigia := c.master.npc(t, c.campaignID, "Vigia", 100, 12)
	f := newFogCaveWith(t, c)
	f.groupVision(t, false)
	e := f.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: vigia.GetId()}},
		npcRolls: []int{6},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		reveal:   []string{"Vigia"},
		at:       map[string][2]int32{"Toren": {6, 7}, "Vigia": {7, 7}, "Pensantus": {5, 8}, "Brisa": {4, 7}},
	})
	f.markHit(t, f.caio, e, "Toren", "Vigia")
	f.torch(t, false)
	e = f.passTo(t, e, "Vigia")
	if f.seesSquare(t, f.caio, 7, 7) || !f.seesSquare(t, f.ana, 7, 7) {
		t.Fatal("want the Vigia in the dark for Toren's player and seen by Pensantus's, or the test proves nothing")
	}
	return f, e
}

// walkVigia is the Vigia's own walk, on its turn: a forced move would fire nothing.
func (f *fogCave) walkVigia(t *testing.T) {
	t.Helper()
	if _, err := f.move(t, f.master, "Vigia", 8, 7); err != nil {
		t.Fatalf("the Vigia's walk: %v", err)
	}
}

func TestTheDamageOfAMarkInTheDarkToTheCasterIsTheMastersThoughAnotherPlayerSeesIt(t *testing.T) {
	t.Parallel()
	f, e := markCave(t)
	f.walkVigia(t)

	f.wantEffects(t, e, "after the move", "Vigia", emberKey, 0)
	if got := byLabel(t, f.get(t, f.ana), "Vigia").GetEffectLabels(); len(got) != 0 {
		t.Errorf("Pensantus's player reads the chips %v, want the mark's gone", got)
	}
	f.wantWaiting(t, f.caio, e, "Toren", "after the move, Toren's player", 0)
	f.wantWaiting(t, f.ana, e, "Pensantus", "after the move, Pensantus's player", 0)
	got := f.wantWaiting(t, f.master, e, "Toren", "after the move, the master", 1)
	if got[0].GetAttackerId() != "" {
		t.Errorf("the master's damage has the attacker %s, want none: no player rolls it", got[0].GetAttackerId())
	}
	for _, u := range []*user{f.caio, f.ana, f.bia} {
		if n := f.damageLinesOf(t, u, e); n != 0 {
			t.Errorf("a player reads %d damage lines, want none", n)
		}
	}
	f.noWait(t)
}

// heardAt moves Brisa to the column and gives the kinds of event each stream heard up to that move, sorted.
func (f *fogCave) heardAt(t *testing.T, marker int32, streams []*watcher) (out [][]string) {
	t.Helper()
	f.markEnd(t, marker)
	for _, w := range streams {
		k := kinds(f.collect(t, w, marker))
		slices.Sort(k)
		out = append(out, k)
	}
	return out
}

// masterSettles has the master discard the damage, or roll it with a typed sum.
func (f *fogCave) masterSettles(t *testing.T, e *playv1.Encounter, pending string, discard bool) {
	t.Helper()
	if !discard {
		f.mustDamage(t, f.master, e, pending, typedDamage(5))
		return
	}
	if _, err := f.settle(t, f.master, e, pending, false); err != nil {
		t.Fatalf("DiscardPendingDamage() error = %v", err)
	}
}

// quietHints is what each player's stream hears of a move of Brisa that follows the move of the marker 3, in a fight
// where the master settles the damage between the two (settle) or does nothing.
func quietHints(t *testing.T, hidden, settle, discard bool) [][]string {
	t.Helper()
	f, e := markCave(t)
	if hidden {
		f.setHidden(t, e, "Vigia")
	}
	f.walkVigia(t)
	got := f.wantWaiting(t, f.master, e, "Toren", "after the move", 1)

	s := f.watchAll(t)
	streams := []*watcher{s.caio, s.ana, s.bia}
	f.heardAt(t, 3, streams)
	if settle {
		f.masterSettles(t, e, got[0].GetId(), discard)
	}
	return f.heardAt(t, 4, streams)
}

// The master's roll and discard of such a damage tell the players' streams nothing when nothing they read changed:
// what reaches them is what they hear in a twin fight where the master does neither. Brisa's second step also changes
// her own sight, so the two steps of one fight are not alike.
func TestTheMastersStepsOnAQuietDamageHintNoPlayer(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name            string
		hidden, discard bool
	}{
		{"a hidden creature, rolled", true, false},
		{"a hidden creature, discarded", true, true},
		{"a creature in the dark, discarded", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			alone := quietHints(t, tc.hidden, false, tc.discard)
			after := quietHints(t, tc.hidden, true, tc.discard)
			for i, who := range []string{"Toren's player", "Pensantus's player", "Brisa's player"} {
				if !slices.Equal(after[i], alone[i]) {
					t.Errorf("%s hears %v, want %v, what Brisa's move alone sends", who, after[i], alone[i])
				}
			}
		})
	}
}
