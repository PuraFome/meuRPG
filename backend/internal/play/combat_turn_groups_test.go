package play

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// groupMember is a combatant of the order at the total, idle: its turn has not come.
func groupMember(id, kind string, total int32) playdb.Combatant {
	return cviewCombatant(id, id, kind, turnIdle, total)
}

// sharedGroupsOf are the shared turns the viewer is told of, each as "a+b", all in one line.
func sharedGroupsOf(v combatViewer, cs ...playdb.Combatant) string {
	d := &encounterData{enc: playdb.Encounter{ID: "enc-g", Status: statusActive, Round: 1}, cs: cs}
	var out []string
	for _, g := range d.view(v, nil, nil, nil, cviewNames).GetSharedTurnGroups() {
		out = append(out, strings.Join(g.GetCombatantIds(), "+"))
	}
	return strings.Join(out, " ")
}

// RN-20: a player is told the shared turns that hold the party before they run.
func TestRN20_ThePlayersSharedTurnsBeforeTheyRun(t *testing.T) {
	t.Parallel()
	player := combatViewer{userID: "u1"}
	pc, other := groupMember("pc", kindPlayer, 10), groupMember("pc2", kindPlayer, 10)
	npc, npc2 := groupMember("g", kindNPC, 10), groupMember("g2", kindNPC, 10)
	familiar := groupMember("fam", kindCreature, 10)
	hidden := groupMember("x", kindNPC, 10)
	hidden.Hidden = true
	down := func(c playdb.Combatant) playdb.Combatant {
		c.Defeated = true
		return c
	}
	commanded := groupMember("wolf", kindCreature, 10)
	commanded.ActsOnOwnerBonus = true
	split := other
	split.Initiative = cviewInt(9)
	shown := hidden
	shown.Hidden = false
	for name, tc := range map[string]struct {
		cs   []playdb.Combatant
		want string
	}{
		"two characters":                         {[]playdb.Combatant{pc, other}, "pc+pc2"},
		"a creature of a character with an NPC":  {[]playdb.Combatant{familiar, npc}, "fam+g"},
		"NPCs alone are no shared turn":          {[]playdb.Combatant{npc, npc2}, ""},
		"a character alone":                      {[]playdb.Combatant{pc}, ""},
		"a tie the master split":                 {[]playdb.Combatant{pc, split}, ""},
		"a hidden member":                        {[]playdb.Combatant{pc, hidden}, ""},
		"the hidden member revealed":             {[]playdb.Combatant{pc, shown}, "pc+x"},
		"a hidden one between two characters":    {[]playdb.Combatant{pc, hidden, other}, "pc+pc2"},
		"the same without the hidden one":        {[]playdb.Combatant{pc, other}, "pc+pc2"},
		"a defeated member has left it":          {[]playdb.Combatant{pc, down(npc), other}, "pc+pc2"},
		"the party member is the defeated one":   {[]playdb.Combatant{down(pc), npc, npc2}, ""},
		"a creature that acts on a bonus action": {[]playdb.Combatant{pc, commanded}, ""},
		"beside the ones it does not hold":       {[]playdb.Combatant{pc, commanded, other}, "pc+pc2"},
	} {
		if got := sharedGroupsOf(player, tc.cs...); got != tc.want {
			t.Errorf("%s: the shared turns = %q, want %q", name, got, tc.want)
		}
		if got := sharedGroupsOf(combatViewer{master: true}, tc.cs...); got != "" {
			t.Errorf("%s: the master is sent %q, want none: he has the totals", name, got)
		}
	}
	fogged := combatViewer{userID: "u1", unseen: map[string]bool{"g": true}}
	if got := sharedGroupsOf(fogged, pc, npc); got != "" {
		t.Errorf("an NPC unseen in the fog is in %q, want no shared turn", got)
	}
}

// The NPCs alone keep their own list, and the turn that is over or not begun has neither.
func TestTheSharedTurnsAreOnlyOfARunningCombat(t *testing.T) {
	t.Parallel()
	cs := []playdb.Combatant{groupMember("pc", kindPlayer, 12), groupMember("pc2", kindPlayer, 12), groupMember("g", kindNPC, 10), groupMember("g2", kindNPC, 10)}
	for _, status := range []string{statusActive, statusSetup, statusEnded} {
		d := &encounterData{enc: playdb.Encounter{ID: "enc-g", Status: status, Round: 1}, cs: slices.Clone(cs)}
		got := d.view(combatViewer{userID: "u1"}, nil, nil, nil, cviewNames)
		want := 0
		if status == statusActive {
			want = 1
		}
		if len(got.GetSharedTurnGroups()) != want || len(got.GetNpcOnlyGroups()) != want {
			t.Errorf("%s: %d shared turns and %d NPC groups, want %d of each", status, len(got.GetSharedTurnGroups()), len(got.GetNpcOnlyGroups()), want)
		}
	}
}

// RN-20: the groups are worked out from the whole order and only then filtered, so a hidden combatant that stands
// between two characters of one total keeps them two turns, whether it has a total of its own or none yet. Filtering
// first would tell the player that they act together.
func TestRN20_TheSharedTurnsComeFromTheWholeOrder(t *testing.T) {
	t.Parallel()
	pc, other := groupMember("pc", kindPlayer, 10), groupMember("pc2", kindPlayer, 10)
	between := groupMember("x", kindNPC, 12)
	between.Hidden = true
	waiting := between
	waiting.Initiative = nil
	for name, x := range map[string]playdb.Combatant{"another total": between, "no total yet": waiting} {
		if got := sharedGroupsOf(combatViewer{userID: "u1"}, pc, x, other); got != "" {
			t.Errorf("%s: the shared turns = %q, want none", name, got)
		}
	}
}

// The table screen has nothing of a shared turn before it runs: the players' copy tells it, and the screen's order
// comes out the same with and without it, with only the one on turn marked.
func TestTheTableScreenSaysNothingOfASharedTurnBeforeItRuns(t *testing.T) {
	t.Parallel()
	first, pc, other := groupMember("g", kindNPC, 15), groupMember("pc", kindPlayer, 10), groupMember("pc2", kindPlayer, 10)
	first.TurnState = turnActing
	current := first.ID
	d := &encounterData{
		enc: playdb.Encounter{ID: "enc-g", Status: statusActive, Round: 1, CurrentCombatantID: &current},
		cs:  []playdb.Combatant{first, pc, other},
	}
	told := d.view(combatViewer{userID: "tv"}, nil, nil, nil, cviewNames)
	if len(told.GetSharedTurnGroups()) != 1 {
		t.Fatalf("shared turns = %v, want the one to come", told.GetSharedTurnGroups())
	}
	silent, ok := proto.Clone(told).(*playv1.Encounter)
	if !ok {
		t.Fatal("proto.Clone() is not an Encounter")
	}
	silent.SharedTurnGroups = nil
	got := tvOrder(told)
	if !slices.EqualFunc(got, tvOrder(silent), func(a, b *playv1.TvCombatant) bool { return proto.Equal(a, b) }) {
		t.Errorf("the screen's order = %v, want the one without the shared turns", got)
	}
	for i, c := range got {
		if c.GetOnTurn() != (i == 0) {
			t.Errorf("%s: on turn = %v", c.GetName(), c.GetOnTurn())
		}
	}
}
