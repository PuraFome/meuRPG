package play

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/maps/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// sightFog is a fog source whose every map is fogged, or none is.
type sightFog struct {
	FogSource
	on bool
}

func (f sightFog) CombatSight(context.Context, string, string) (link.CombatSight, error) {
	if !f.on {
		return nil, nil
	}
	return struct{ link.CombatSight }{}, nil
}

// openCombat is the open combat a settling finds once it holds the lock; nil for none.
type openCombat struct{ enc *playdb.Encounter }

func (o openCombat) GetOpenEncounter(context.Context, string) (playdb.Encounter, error) {
	if o.enc == nil {
		return playdb.Encounter{}, pgx.ErrNoRows
	}
	return *o.enc, nil
}

func TestASettlingGoesOnOnlyWithTheSightOfTheCombatAsItStands(t *testing.T) {
	t.Parallel()
	mapID := "map"
	combat := &playdb.Encounter{ID: "e", MapID: &mapID, Revision: 2, Status: statusActive}
	read := func(rev int32) settleSight { return settleSight{sight: &fogSight{rev: rev}, encounterID: "e"} }
	for _, c := range []struct {
		name   string
		read   settleSight
		fog    bool
		combat *playdb.Encounter
		stale  bool
	}{
		{"the sight of the combat", read(2), true, combat, false},
		{"the combat changed", read(1), true, combat, true},
		{"the combat ended", read(2), true, nil, true},
		{"no fog", settleSight{}, false, combat, false},
		{"no combat", settleSight{}, true, nil, false},
		{"a fog turned on, or a combat begun, since the read", settleSight{}, true, combat, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := &Service{fog: sightFog{on: c.fog}}
			ctx := context.WithValue(t.Context(), settleSightKey{}, c.read)
			if err := s.checkSettleSight(ctx, openCombat{c.combat}.GetOpenEncounter, "session"); errors.Is(err, errSightStale) != c.stale || (!c.stale && err != nil) {
				t.Errorf("checkSettleSight() = %v, want stale %v", err, c.stale)
			}
		})
	}
}

func TestASettlingOutsideSettlingSightIsRefused(t *testing.T) {
	t.Parallel()
	if _, err := new(Service).settlingTx(t.Context(), combatTx{}); err == nil {
		t.Error("settlingTx() with no sight read = nil error, want a refusal")
	}
}
