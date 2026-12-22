package characters

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/characters/charactersdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

func TestACreatureHoversWhenItsStatBlockDoes(t *testing.T) {
	t.Parallel()
	srd, err := rules.LoadSRD()
	if err != nil {
		t.Fatalf("LoadSRD() error = %v", err)
	}
	for key, want := range map[string]bool{"monster:air-elemental": true, "monster:giant-eagle": false} {
		v := creatureView{CharacterCreature: charactersdb.CharacterCreature{MonsterKey: key}}
		if got := creatureOf(srd, v).Hovers; got != want {
			t.Errorf("%s: Hovers = %v, want %v", key, got, want)
		}
	}
}
