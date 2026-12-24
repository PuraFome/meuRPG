package play

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The longest key an attack of a creature of the table has, "creature:<slug>@mesa#<slug of the attack's name>", is a
// request's to name. It fails the day a slug or a name may be longer than the limit holds.
func TestAttackKeyHoldsATableCreaturesLongest(t *testing.T) {
	t.Parallel()
	longest := len(rules.CreatureKeyPrefix) + rules.MaxSlugLength + len("@mesa") + len("#") + rules.MaxNameRunes
	if longest > maxAttackKeyLength {
		t.Errorf("the longest key has %d characters, the limit is %d", longest, maxAttackKeyLength)
	}
}
