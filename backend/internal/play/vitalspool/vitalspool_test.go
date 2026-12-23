package vitalspool

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

func TestAPoolIsReadByItsKey(t *testing.T) {
	t.Parallel()
	v := &playv1.CharacterVitals{Resources: []*playv1.ResourceUsage{{Key: "ki", NamePt: "Ki", Total: 3, Used: 1, Recharge: rulesv1.Recharge_RECHARGE_SHORT_REST}}}
	if left, ok := Left(v, "ki"); left != 2 || !ok || Name(v, "ki") != "Ki" || Recharge(v, "ki") != rulesv1.Recharge_RECHARGE_SHORT_REST {
		t.Errorf("ki = %d, %v, %q, %v", left, ok, Name(v, "ki"), Recharge(v, "ki"))
	}
	if left, ok := Left(v, "rage"); left != 0 || ok || Name(v, "rage") != "" || Recharge(v, "rage") != rulesv1.Recharge_RECHARGE_UNSPECIFIED {
		t.Errorf("a pool the character lacks = %d, %v", left, ok)
	}
}
