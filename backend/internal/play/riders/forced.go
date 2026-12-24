package riders

import "github.com/PuraFome/meuRPG/backend/internal/rules/grid"

// Forced is what a spell or a feature of the catalog makes of a failed save beside its damage. Adding a pusher is
// adding a row to forced.
type Forced struct {
	// PushFeet is how far the creature is moved.
	PushFeet int
	// MaxSize is the largest creature that is moved; 0 means any size (the SRD text of the two riders below names
	// none).
	MaxSize grid.Size
}

// The keys of the riders of the catalog that push.
const (
	SpellThunderwave = "spell:thunderwave"
	FeatureOpenHand  = "feature:open-hand-technique"
)

// The distances the SRD text gives.
const (
	thunderwavePushedFeet = 10 // "pushed 10 feet away from you"
	openHandPushFeet      = 15 // "you can push it up to 15 feet away from you"
)

var forced = map[string]Forced{
	SpellThunderwave: {PushFeet: thunderwavePushedFeet},
	FeatureOpenHand:  {PushFeet: openHandPushFeet},
}

// ForcedOf is the push of a key, false for one that pushes nobody.
func ForcedOf(key string) (Forced, bool) {
	f, ok := forced[key]
	return f, ok
}
