package play

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

func TestAidTargetsOf(t *testing.T) {
	t.Parallel()
	targets, err := json.Marshal([]castTarget{
		{ID: "a", Effect: castMaxHP, Amount: 5, Before: 20, After: 25},
		{ID: "b", Effect: castNarrated},
		{ID: "c", Effect: castHeal, Amount: 3},
		{ID: "d", Effect: castMaxHP, Amount: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := aidTargetsOf(playdb.SpellCast{Targets: targets})
	var ids []string
	for _, g := range got {
		ids = append(ids, g.ID)
	}
	if want := []string{"a", "d"}; !slices.Equal(ids, want) {
		t.Errorf("aidTargetsOf() = %v, want %v", ids, want)
	}
}
