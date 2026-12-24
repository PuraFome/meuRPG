package play

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// A feature's push of a creature of more than one square moves its whole space (#869, RN-21). This test needs the
// database.

func TestAFeaturesPushStopsWhereTheWholeSpaceOfALargeCreatureDoesNotFit(t *testing.T) {
	t.Parallel()
	a, e := effectMonsterFight(t, ogreKey, moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit))
	a.put(t, "Brisa", 7, 4) // in the way of the ogre's second row alone
	a.hitFoe(t, e, "Alvo")
	a.answerFeature(t, e, featurePush, nil)
	line := a.lastRiderLine(t)
	if got := a.squareOfLabel(t, "Alvo"); got != [2]int32{5, 3} || line.GetPushedFt() != 5 || !line.GetPushStopped() {
		t.Errorf("the ogre stands at %v, line %v; want (5, 3) and stopped at 5 ft", got, line)
	}
}
