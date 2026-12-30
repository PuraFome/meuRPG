package play

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/settling"
)

// openCombat is the open combat a transaction finds once it holds the lock; nil for none.
type openCombat struct{ enc *playdb.Encounter }

func (o openCombat) GetOpenEncounter(context.Context, string) (playdb.Encounter, error) {
	if o.enc == nil {
		return playdb.Encounter{}, pgx.ErrNoRows
	}
	return *o.enc, nil
}

// settlingAfter is a settling read as read whose transaction found the combat under the lock.
func settlingAfter(t *testing.T, read *settleSight, found *playdb.Encounter) context.Context {
	t.Helper()
	ctx := settling.With(t.Context(), read)
	if err := noteSettling(ctx, read, openCombat{found}.GetOpenEncounter, "session"); err != nil {
		t.Fatalf("noteSettling() error = %v", err)
	}
	return ctx
}

func TestASettlingGoesOnOnlyWithTheSightOfTheCombatAsItStands(t *testing.T) {
	t.Parallel()
	combat := &playdb.Encounter{ID: "e", Revision: 2}
	read := settling.At{ID: "e", Revision: 2}
	broken := errors.New("the fog cannot be read")
	for _, c := range []struct {
		name  string
		read  settleSight
		found *playdb.Encounter
		want  error
	}{
		{"the combat that was read", settleSight{Combat: read}, combat, nil},
		{"the combat ended", settleSight{Combat: read}, nil, errSettleStale},
		{"no combat", settleSight{}, nil, nil},
		{"a combat begun since the read", settleSight{}, combat, errSettleStale},
		{"the read failed", settleSight{Err: broken}, combat, broken},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if _, err := new(Service).settlingTx(settlingAfter(t, &c.read, c.found), combatTx{}); !errors.Is(err, c.want) {
				t.Errorf("settlingTx() error = %v, want %v", err, c.want)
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
