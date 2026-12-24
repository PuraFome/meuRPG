package play

import (
	"context"
	"fmt"

	"github.com/PuraFome/meuRPG/backend/internal/play/featurestate"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// The state of a feature on a combatant (combatants.feature_state, docs/architecture/play/feature-state.md): one JSON
// object, a key per feature, each entry saying how often the feature was used for as long as its scope lasts. Nothing
// resets an entry: it is live while its mark matches now, and a stale one reads as empty and goes on the next write.

// stateNowOf is the moment of the encounter.
func stateNowOf(enc playdb.Encounter) featurestate.Now {
	return featurestate.Now{Turn: turnKey(enc), Round: enc.Round}
}

// saveFeatureState writes the document of a combatant inside the combat's transaction: the stale entries go, the limits are
// checked, and the whole document replaces the one stored.
func saveFeatureState(ctx context.Context, c *combatTx, combatantID string, fs featurestate.State, now featurestate.Now) error {
	fs.Prune(now)
	if err := fs.Validate(); err != nil {
		return err
	}
	if err := c.q.SetCombatantFeatureState(ctx, playdb.SetCombatantFeatureStateParams{ID: combatantID, FeatureState: fs.Bytes()}); err != nil {
		return fmt.Errorf("write the feature state: %w", err)
	}
	return nil
}

// featureUsedThisTurn says the combatant's feature has an entry of this turn (the once-per-turn mark).
func featureUsedThisTurn(attacker playdb.Combatant, enc playdb.Encounter, key string) bool {
	e, ok := featurestate.Read(attacker.FeatureState).Live(key, stateNowOf(enc))
	return ok && e.S == featurestate.ScopeTurn
}
