package play

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
)

// Without a map two auras that slow and hold the same creature halve its speed once, a spared one keeps it whole, and
// nothing stored changes.
func TestTwoAurasWithoutAMapHalveASpeedOnce(t *testing.T) {
	t.Parallel()
	aura := func(owner string) *zone {
		members := zonedef.Listed([]string{"enemy", "ally"})
		return &zone{row: playdb.SpellZone{OwnerID: owner}, def: zonedef.Def{Slows: true, SparesAllies: true}, members: &members}
	}
	cs := []playdb.Combatant{
		{ID: "one", Side: "party"},
		{ID: "two", Side: "party"},
		{ID: "ally", Side: "party", EffectSpeedPct: 100},
		{ID: "enemy", Side: "enemies", EffectSpeedPct: 100},
	}
	got := withZoneSlow(cs, []*zone{aura("one"), aura("two")})
	if got[3].EffectSpeedPct != 50 || got[2].EffectSpeedPct != 100 {
		t.Errorf("speeds = enemy %d%%, ally %d%%, want 50 and 100", got[3].EffectSpeedPct, got[2].EffectSpeedPct)
	}
	if cs[3].EffectSpeedPct != 100 {
		t.Errorf("the slice given = %d%%, want it untouched", cs[3].EffectSpeedPct)
	}
}
