package characters

import (
	"slices"
	"testing"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// TestCreaturesPagesOfASearch: the pages of a name search follow the search's
// order (exact name, prefix, rest) with no row repeated or left out.
func TestCreaturesPagesOfASearch(t *testing.T) {
	t.Parallel()
	content := loadRules(t)
	var got []string
	msg := &rulesv1.ListCreaturesRequest{Query: "lobo", PageSize: 2}
	for range 5 {
		page, err := readCreaturesPage(msg)
		if err != nil {
			t.Fatal(err)
		}
		list, err := content.ListCreatures(page.filter)
		if err != nil {
			t.Fatal(err)
		}
		res, err := page.of(list, msg)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range res.GetCreatures() {
			got = append(got, c.GetKey())
		}
		if msg.PageToken = res.GetNextPageToken(); msg.PageToken == "" {
			break
		}
	}
	whole, err := content.ListCreatures(rules.CreatureFilter{Query: "lobo"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"monster:wolf", "monster:dire-wolf", "monster:winter-wolf", "monster:giant-wolf-spider", "monster:werewolf-wolf"}
	if !slices.Equal(got, want) || len(whole) != len(want) {
		t.Errorf("the pages of \"lobo\" = %v (%d in all), want %v", got, len(whole), want)
	}
}
