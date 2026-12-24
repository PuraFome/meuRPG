package zonedef

import (
	"context"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// Laid says a cast laid its area as a zone, from what its event holds: the server placed the area on the map or kept it
// without one (laid: on a map without a point only for an area that starts at the caster) and the spell keeps one, an SRD spell (a wall too) or a table spell with a zone of its own. A cast that failed laid none. campaign reads the campaign's rules, only for a
// spell that is no SRD zone; nil when they cannot be read.
func Laid(ctx context.Context, spellKey string, laid, failed bool, campaign func(context.Context) *rules.Content) bool {
	if !laid || failed {
		return false
	}
	if _, srd := Of(spellKey); srd {
		return true
	}
	content := campaign(ctx)
	if content == nil {
		return false
	}
	_, table := content.SpellZone(spellKey)
	return table
}
