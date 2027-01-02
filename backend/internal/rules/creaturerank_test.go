package rules

import (
	"slices"
	"testing"
)

// TestListCreaturesSearchOrder: with a query, a name that equals it comes
// first, then the names that begin with it, then the rest; inside each the
// order is the Portuguese one.
func TestListCreaturesSearchOrder(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	keys := func(query string) []string {
		var out []string
		for _, e := range mustList(t, c, CreatureFilter{Query: query}) {
			out = append(out, e.Key)
		}
		return out
	}
	wolves := []string{
		"monster:wolf", "monster:dire-wolf", "monster:winter-wolf", // "Lobo", then "Lobo ..."
		"monster:giant-wolf-spider", "monster:werewolf-wolf", // "lobo" in the middle
	}
	for _, tc := range []struct {
		name, query string
		want        []string // the first rows of the list
	}{
		{"an exact Portuguese name, then the prefixes", "lobo", wolves},
		{"capitals and spaces", "  LOBO ", wolves},
		{"a prefix that is not a whole word", "orc", []string{"monster:orc", "monster:killer-whale", "monster:swarm-of-bats"}},
		{"an exact English name", "mage", []string{"monster:mage", "monster:archmage"}},
		// "Batedor" begins with "bat" too and comes before "Morcego" in Portuguese.
		{"an exact English name before an earlier Portuguese prefix", "bat", []string{"monster:bat", "monster:scout"}},
		// "Urso-coruja" is "Owlbear"; "Coruja gigante" has "owl" in the middle and comes before it in Portuguese.
		{"an English prefix before an earlier name that only has it inside", "owl", []string{"monster:owl", "monster:owlbear", "monster:giant-owl"}},
		{"an exact English name that no Portuguese name has", "wolf", []string{"monster:wolf", "monster:giant-wolf-spider"}},
		{"an accent in the query", "Rã", []string{"monster:frog"}},
		{"no accent in the query", "aguia", []string{"monster:eagle", "monster:giant-eagle"}},
	} {
		got := keys(tc.query)
		if len(got) < len(tc.want) || !slices.Equal(got[:len(tc.want)], tc.want) {
			t.Errorf("%s: %q = %v, want it to begin with %v", tc.name, tc.query, got, tc.want)
		}
	}
	byName := func(a, b CreatureEntry) int { return comparePT(a.NamePT, b.NamePT) }
	for _, query := range []string{"", "   "} {
		if all := mustList(t, c, CreatureFilter{Query: query}); len(all) != 334 || !slices.IsSortedFunc(all, byName) {
			t.Errorf("a blank query %q: %d creatures, sorted by Portuguese name = %v", query, len(all), slices.IsSortedFunc(all, byName))
		}
	}
	// Past the exact and the prefix names, the rest keep the Portuguese order.
	if rest := mustList(t, c, CreatureFilter{Query: "lobo"})[3:]; !slices.IsSortedFunc(rest, byName) {
		t.Errorf("the rest of \"lobo\" is not sorted: %v", rest)
	}
}

// TestListCreaturesSearchOrderTableCreature: a table creature ranks like one of
// the SRD's.
func TestListCreaturesSearchOrderTableCreature(t *testing.T) {
	t.Parallel()
	c := withOverlayOn(t, loadForTest(t), creatureOverlay(packLeaderCreature()))
	var got []string
	for _, e := range mustList(t, c, CreatureFilter{Query: "lobo"}) {
		got = append(got, e.Key)
	}
	want := []string{"monster:wolf", packLeader, "monster:dire-wolf", "monster:winter-wolf"}
	if len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
		t.Errorf("\"lobo\" = %v, want it to begin with %v", got, want)
	}
}
