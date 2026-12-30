package play

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/latejoin"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/seat"
)

// The place table of a corrected initiative (#1668): for every place of the turn, every combatant and every new total,
// each living combatant acts once in the round of the correction and once in the next. Pure: the orders are rows in
// memory, played with the real nextTurnGroup and the step startTurn takes when the round changes.

// entrant is a combatant of a world: a player's, of this total; the edits make it another thing.
func entrant(id string, total int32, edits ...func(*playdb.Combatant)) playdb.Combatant {
	c := playdb.Combatant{ID: id, Kind: kindPlayer, CharacterID: "of-" + id, Initiative: &total, TurnState: turnIdle}
	for _, edit := range edits {
		edit(&c)
	}
	return c
}

func enemy(c *playdb.Combatant)    { c.Kind = kindNPC }
func defeated(c *playdb.Combatant) { c.Defeated = true }

// inPack is one of the creatures of one casting.
func inPack(c *playdb.Combatant) {
	c.Kind, c.CharacterID, c.SummonGroupID = kindCreature, "of-A", new("wolves")
}

// commandedBy is a creature the owner's bonus action commands.
func commandedBy(owner string) func(*playdb.Combatant) {
	return func(c *playdb.Combatant) {
		c.Kind, c.CharacterID, c.ActsOnOwnerBonus = kindCreature, "of-"+owner, true
	}
}

// ride sits rider on the controlled mount: the mount takes the rider's total and keeps its own.
func ride(t *testing.T, cs []playdb.Combatant, rider, mount string) []playdb.Combatant {
	t.Helper()
	out := slices.Clone(cs)
	r := slices.IndexFunc(out, func(c playdb.Combatant) bool { return c.ID == rider })
	m := slices.IndexFunc(out, func(c playdb.Combatant) bool { return c.ID == mount })
	prior, err := json.Marshal(priorInit{Initiative: out[m].Initiative})
	if err != nil {
		t.Fatal(err)
	}
	out[r].MountedOnID = new(mount)
	out[m].MountKind, out[m].MountPriorInit, out[m].Initiative = mountKindControlled, prior, out[r].Initiative
	return orderCombatants(out)
}

// fightOf is the combat at the start: in order, nobody on turn.
func fightOf(cs ...playdb.Combatant) []playdb.Combatant {
	for i := range cs {
		cs[i].OrderIndex = int32(i)
	}
	cs = orderCombatants(cs)
	for i := range cs {
		cs[i].OrderIndex = int32(i)
	}
	return cs
}

// play is a fight being played in memory.
type play struct {
	cs      []playdb.Combatant
	current string
	round   int32
}

// pass gives the turn to the next group, and lists who is in it.
func (p *play) pass(t *testing.T) []string {
	t.Helper()
	return p.passWithout(t, "")
}

// passWithout is pass when skip is leaving the fight and takes no turn.
func (p *play) passWithout(t *testing.T, skip string) []string {
	t.Helper()
	ids, newRound, ok := nextTurnGroup(p.cs, p.current, skip)
	if !ok {
		t.Fatal("nobody can play")
	}
	if newRound {
		p.round, p.cs = p.round+1, nextRound(p.cs)
	}
	turn := append(slices.Clone(ids), seat.Followers(p.cs, seatOf, ids)...)
	p.cs = slices.Clone(p.cs)
	for i := range p.cs {
		p.cs[i].TurnState = turnIdle
		if slices.Contains(turn, p.cs[i].ID) {
			p.cs[i].TurnState = turnActing
		}
	}
	p.current = ids[0]
	return turn
}

// toPlace plays the fight up to the n-th turn of round 2 and lists who was on turn in that round; ok is false when the
// round has fewer turns.
func toPlace(t *testing.T, cs []playdb.Combatant, n int) (p *play, acted []string, ok bool) {
	t.Helper()
	p = &play{cs: cs, round: 1}
	for p.round < 2 {
		acted = p.pass(t)
	}
	for range n {
		acted = append(acted, p.pass(t)...)
	}
	return p, acted, p.round == 2
}

// finish plays the round of the correction out and the whole next one.
func (p *play) finish(t *testing.T, acted []string) (this, next []string, during []playdb.Combatant) {
	t.Helper()
	return p.finishFrom(t, acted, nil)
}

// finishFrom is finish when the next round may have begun already, with these turns.
func (p *play) finishFrom(t *testing.T, acted, begun []string) (this, next []string, during []playdb.Combatant) {
	t.Helper()
	this, next = acted, begun
	for range 3 * len(p.cs) {
		turn := p.pass(t)
		switch p.round {
		case 2:
			this = append(this, turn...)
		case 3:
			next, during = append(next, turn...), p.cs
		default:
			return this, next, during
		}
	}
	t.Fatal("the rounds never end")
	return nil, nil, nil
}

// onceEach fails for a living combatant that did not act exactly once in the turns.
func onceEach(t *testing.T, round, what string, cs []playdb.Combatant, turns []string) {
	t.Helper()
	for _, c := range cs {
		if c.Defeated {
			continue
		}
		n := 0
		for _, id := range turns {
			if id == c.ID {
				n++
			}
		}
		switch {
		case n == 0:
			t.Errorf("%s: in %s %s never acts (%v)", what, round, c.ID, turns)
		case n > 1:
			t.Errorf("%s: in %s %s acts %d times (%v)", what, round, c.ID, n, turns)
		}
	}
}

// turnSide is where the group of id stands against the group on turn: -1 before it, 0 in it, 1 after.
func turnSide(cs []playdb.Combatant, id string) int {
	mine, turn, _ := latejoin.InTurns(groupRuns(cs), id, inTurnsRow)
	return cmp.Compare(mine, turn)
}

// inCurrent are the ids of the group that holds current, in any order.
func inCurrent(cs []playdb.Combatant, current string) []string {
	for _, g := range groupRuns(cs) {
		var ids []string
		for _, c := range g {
			ids = append(ids, c.ID)
		}
		if slices.Contains(ids, current) {
			slices.Sort(ids)
			return ids
		}
	}
	return nil
}

// correct applies one correction and checks what it may not change on the spot.
func (p *play) correct(t *testing.T, what, id string, total int32) {
	t.Helper()
	after, waits := correctedOrder(p.cs, id, total)
	if was, is := inCurrent(p.cs, p.current), inCurrent(after, p.current); !slices.Equal(was, is) {
		t.Errorf("%s: the turn on now was %v and is %v", what, was, is)
	}
	if !waits {
		for _, c := range p.cs {
			if was, is := turnSide(p.cs, c.ID), turnSide(after, c.ID); was != is {
				t.Errorf("%s: worth at once, but %s goes from side %d of the turn to %d", what, c.ID, was, is)
			}
		}
	}
	p.cs = after
}

// totalsAround are the new totals to try: above the first, between each two neighbours, equal to each, below the last.
func totalsAround(cs []playdb.Combatant) []int32 {
	var have []int32
	for _, c := range cs {
		have = append(have, *c.Initiative)
	}
	slices.Sort(have)
	have = slices.Compact(have)
	out := []int32{have[0] - 3, have[len(have)-1] + 3}
	for i, n := range have {
		out = append(out, n)
		if i > 0 {
			out = append(out, (have[i-1]+n)/2)
		}
	}
	return out
}

// correctable says whether the combatant takes a correction of its own.
func correctable(cs []playdb.Combatant, c playdb.Combatant) bool {
	return !c.Defeated && !c.ActsOnOwnerBonus && riderJoined(cs, c) == nil
}

// totalNow is the total a combatant has of its own: of a ridden mount, the one it keeps.
func totalNow(t *testing.T, cs []playdb.Combatant, id string) int32 {
	t.Helper()
	i := slices.IndexFunc(cs, func(c playdb.Combatant) bool { return c.ID == id })
	if len(cs[i].MountPriorInit) == 0 {
		return *cs[i].Initiative
	}
	var p priorInit
	if err := json.Unmarshal(cs[i].MountPriorInit, &p); err != nil {
		t.Fatal(err)
	}
	return *p.Initiative
}

// placeCase is one correction, or two one after the other, of one combatant with the turn at one place.
func placeCase(t *testing.T, cs []playdb.Combatant, place int, id string, totals ...int32) {
	t.Helper()
	p, acted, ok := toPlace(t, cs, place)
	if !ok {
		return
	}
	what := fmt.Sprintf("turn %d, %s to %v", place, id, totals)
	for _, total := range totals {
		p.correct(t, what, id, total)
	}
	this, next, during := p.finish(t, acted)
	onceEach(t, "the round of the correction", what, cs, this)
	onceEach(t, "the next round", what, cs, next)
	if got, want := totalNow(t, during, id), totals[len(totals)-1]; got != want {
		t.Errorf("%s: in the next round %s has %d, want %d", what, id, got, want)
	}
}

// everyPlace runs one or two corrections of every correctable combatant at every place of the turn.
func everyPlace(t *testing.T, cs []playdb.Combatant, twice bool) {
	t.Helper()
	for place := range len(groupRuns(cs)) {
		for _, c := range cs {
			if !correctable(cs, c) {
				continue
			}
			everyTotal(t, cs, place, c.ID, twice)
		}
	}
}

// everyTotal runs the corrections of one combatant at one place.
func everyTotal(t *testing.T, cs []playdb.Combatant, place int, id string, twice bool) {
	t.Helper()
	for _, total := range totalsAround(cs) {
		for _, then := range secondTotals(cs, twice) {
			placeCase(t, cs, place, id, append([]int32{total}, then...)...)
		}
		if t.Failed() {
			return // the first broken case says enough
		}
	}
}

// secondTotals are the totals of the second correction: none when there is only one.
func secondTotals(cs []playdb.Combatant, twice bool) [][]int32 {
	if !twice {
		return [][]int32{nil}
	}
	var out [][]int32
	for _, n := range totalsAround(cs) {
		out = append(out, []int32{n})
	}
	return out
}

// placeWorlds are the orders the table plays.
func placeWorlds(t *testing.T) map[string][]playdb.Combatant {
	t.Helper()
	pair := fightOf(entrant("A", 20), entrant("B", 15), entrant("Mount", 8, enemy), entrant("D", 5))
	return map[string][]playdb.Combatant{
		"all alone":    fightOf(entrant("A", 20), entrant("B", 15), entrant("C", 10, enemy), entrant("D", 5)),
		"a joint turn": fightOf(entrant("A", 20), entrant("B", 12), entrant("C", 12), entrant("D", 5, enemy)),
		"a summon group of three": fightOf(entrant("A", 20), entrant("W1", 12, inPack), entrant("W2", 12, inPack),
			entrant("W3", 12, inPack), entrant("C", 8, enemy)),
		"a commanded creature": fightOf(entrant("A", 20), entrant("Owner", 15), entrant("Cannon", 15, commandedBy("Owner")),
			entrant("C", 10, enemy), entrant("D", 5)),
		"a controlled mount and its rider": ride(t, pair, "B", "Mount"),
		"a defeated NPC":                   fightOf(entrant("A", 20), entrant("Down", 14, enemy, defeated), entrant("C", 10), entrant("D", 5, enemy)),
	}
}

func TestInitiativePlaces(t *testing.T) {
	t.Parallel()
	for name, cs := range placeWorlds(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			everyPlace(t, cs, false)
		})
		t.Run(name+", twice", func(t *testing.T) {
			t.Parallel()
			everyPlace(t, cs, true)
		})
	}
}

// A mount corrected while nobody rides it, and ridden while the correction waits: the ride ends in the round the total
// is worth from. In that round each acts once, and the mount gets the corrected total back.
func TestInitiativePlacesOfAMountRiddenWhileItWaits(t *testing.T) {
	t.Parallel()
	cs := fightOf(entrant("A", 20), entrant("B", 15), entrant("Mount", 8, enemy), entrant("D", 5))
	for place := range len(groupRuns(cs)) {
		for _, total := range totalsAround(cs) {
			p, acted, _ := toPlace(t, cs, place)
			what := fmt.Sprintf("turn %d, the mount to %d, then ridden", place, total)
			p.correct(t, what, "Mount", total)
			p.cs = ride(t, p.cs, "B", "Mount")
			_, next, during := p.finish(t, acted)
			onceEach(t, "the next round", what, cs, next)
			if got := totalNow(t, during, "Mount"); got != total {
				t.Errorf("%s: the mount gets %d back, want %d", what, got, total)
			}
			if t.Failed() {
				return
			}
		}
	}
}

// leave takes id out of the fight as leaveTurn does, and lists who the turn passed to, nil when it did not pass.
func (p *play) leave(t *testing.T, id string) (turn []string) {
	t.Helper()
	if on := inCurrent(p.cs, p.current); slices.Contains(on, id) {
		if others := slices.DeleteFunc(on, func(o string) bool { return o == id }); len(others) > 0 {
			p.current = others[0]
		} else {
			turn = p.passWithout(t, id)
		}
	}
	p.cs = slices.DeleteFunc(slices.Clone(p.cs), func(c playdb.Combatant) bool { return c.ID == id })
	return turn
}

// waitingLeaves is one correction that waits, and then its combatant is removed or defeated before the round changes.
func waitingLeaves(t *testing.T, cs []playdb.Combatant, place int, id string, total int32, removed bool) {
	t.Helper()
	p, acted, ok := toPlace(t, cs, place)
	if !ok {
		return
	}
	what := fmt.Sprintf("turn %d, %s to %d, then gone (removed %v)", place, id, total, removed)
	p.correct(t, what, id, total)
	if !slices.ContainsFunc(p.cs, waitsForRound) {
		return
	}
	var next []string
	stayed := slices.DeleteFunc(slices.Clone(cs), func(c playdb.Combatant) bool { return c.ID == id })
	if removed {
		if turn := p.leave(t, id); p.round == 2 {
			acted = append(acted, turn...)
		} else {
			next = turn
		}
	} else {
		p.cs = slices.Clone(p.cs)
		p.cs[slices.IndexFunc(p.cs, func(c playdb.Combatant) bool { return c.ID == id })].Defeated = true
	}
	this, next, _ := p.finishFrom(t, acted, next)
	onceEach(t, "the round of the correction", what, stayed, this)
	onceEach(t, "the next round", what, stayed, next)
}

func TestInitiativePlacesOfOneThatLeavesWhileItWaits(t *testing.T) {
	t.Parallel()
	for name, cs := range placeWorlds(t) {
		if name == "a commanded creature" || name == "a controlled mount and its rider" {
			continue // leave does not take their followers along
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			everyLeaver(t, cs)
		})
	}
}

// everyLeaver runs waitingLeaves for every correctable combatant, place and total.
func everyLeaver(t *testing.T, cs []playdb.Combatant) {
	t.Helper()
	for place := range len(groupRuns(cs)) {
		for _, c := range cs {
			if !correctable(cs, c) {
				continue
			}
			for _, total := range totalsAround(cs) {
				waitingLeaves(t, cs, place, c.ID, total, true)
				waitingLeaves(t, cs, place, c.ID, total, false)
			}
			if t.Failed() {
				return
			}
		}
	}
}

// twoCase is the correction of two combatants, one after the other, with the turn at one place.
func twoCase(t *testing.T, cs []playdb.Combatant, place int, ids [2]string, totals [2]int32) {
	t.Helper()
	p, acted, ok := toPlace(t, cs, place)
	if !ok {
		return
	}
	what := fmt.Sprintf("turn %d, %v to %v", place, ids, totals)
	for i, id := range ids {
		p.correct(t, what, id, totals[i])
	}
	this, next, during := p.finish(t, acted)
	onceEach(t, "the round of the correction", what, cs, this)
	onceEach(t, "the next round", what, cs, next)
	for i, id := range ids {
		if got := totalNow(t, during, id); got != totals[i] {
			t.Errorf("%s: in the next round %s has %d, want %d", what, id, got, totals[i])
		}
	}
}

// pairsOf are the pairs of correctable combatants that do not move together.
func pairsOf(cs []playdb.Combatant) [][2]string {
	var out [][2]string
	for i, a := range cs {
		for _, b := range cs[i+1:] {
			if correctable(cs, a) && correctable(cs, b) && !movedWith(cs, a)[b.ID] {
				out = append(out, [2]string{a.ID, b.ID})
			}
		}
	}
	return out
}

func TestInitiativePlacesOfTwoCorrected(t *testing.T) {
	t.Parallel()
	for name, cs := range placeWorlds(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for place := range len(groupRuns(cs)) {
				everyPair(t, cs, place)
			}
		})
	}
}

// everyPair runs twoCase for every pair and both totals at one place.
func everyPair(t *testing.T, cs []playdb.Combatant, place int) {
	t.Helper()
	for _, ids := range pairsOf(cs) {
		for _, first := range totalsAround(cs) {
			for _, second := range totalsAround(cs) {
				twoCase(t, cs, place, ids, [2]int32{first, second})
			}
			if t.Failed() {
				return
			}
		}
	}
}

// A ridden creature of a summon whose others are corrected keeps the new total for when the ride ends, and follows its
// rider until then: at once before the fight's first turn, and from the next round when it has to wait.
func TestInitiativeOfARiddenSummonWhoseOthersAreCorrected(t *testing.T) {
	t.Parallel()
	cs := ride(t, fightOf(entrant("A", 20), entrant("W1", 12, inPack), entrant("W2", 12, inPack), entrant("C", 8, enemy)), "A", "W1")
	check := func(t *testing.T, what string, now []playdb.Combatant, kept int32) {
		t.Helper()
		ridden, _ := combatantByID(now, "W1")
		if got := totalNow(t, now, "W1"); got != kept || *ridden.Initiative != 20 {
			t.Errorf("%s: the ridden wolf keeps %d and has %d, want %d and its rider's 20", what, got, *ridden.Initiative, kept)
		}
	}
	after, waits := correctedOrder(cs, "W2", 3)
	if waits {
		t.Fatal("with nobody on turn the total waits")
	}
	check(t, "at once", after, 3)

	p, acted, _ := toPlace(t, cs, 0)
	p.correct(t, "the other wolf to 30", "W2", 30)
	if !slices.ContainsFunc(p.cs, waitsForRound) {
		t.Fatal("the total does not wait: the row checks nothing")
	}
	check(t, "while it waits", p.cs, 12)
	_, _, during := p.finish(t, acted)
	check(t, "in the next round", during, 30)
}
