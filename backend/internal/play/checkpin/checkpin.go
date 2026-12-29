// Package checkpin writes and reads the circumstances of a check kept with a roll that waits for an answer
// (playv1.CheckPin).
package checkpin

import (
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// Of is the circumstances to keep: the sources, each marked when hide says the roller may not read it, and the Helps.
func Of(sources []combat.Source, hide func(combat.Source) bool, helps []string) *playv1.CheckPin {
	out := &playv1.CheckPin{HelpIds: helps}
	for _, src := range sources {
		out.Sources = append(out.Sources, &playv1.CheckPinSource{
			Kind: src.Kind, Effect: effectNumber(src.Effect), Condition: src.Condition, Against: src.Against,
			Hidden: hide != nil && hide(src),
		})
	}
	return out
}

// Sources are the circumstances kept, and whether each one is hidden from the roller. A pin keeps no name of a fear: it is read from the circumstances of now, and a fear whose source is out of sight by then has none.
func Sources(pin *playv1.CheckPin, now []combat.Source) (sources []combat.Source, hidden func(combat.Source) bool) {
	kept := map[combat.Source]bool{}
	for _, p := range pin.GetSources() {
		src := combat.Source{Kind: p.GetKind(), Effect: effectOf(p.GetEffect()), Condition: p.GetCondition(), Against: p.GetAgainst()}
		if i := slices.IndexFunc(now, func(n combat.Source) bool { return n.Kind == src.Kind }); i >= 0 {
			src.Fear = now[i].Fear
		}
		sources = append(sources, src)
		if p.GetHidden() {
			kept[src] = true
		}
	}
	return sources, func(src combat.Source) bool { return kept[src] }
}

// The numbers a pin writes for the modes: the stored form, whatever the constants become.
const (
	keptAdvantage    = 1
	keptDisadvantage = 2
)

func effectNumber(m combat.RollMode) int32 {
	switch m {
	case combat.ModeAdvantage:
		return keptAdvantage
	case combat.ModeDisadvantage:
		return keptDisadvantage
	case combat.ModeNormal:
	}
	return 0
}

func effectOf(n int32) combat.RollMode {
	switch n {
	case keptAdvantage:
		return combat.ModeAdvantage
	case keptDisadvantage:
		return combat.ModeDisadvantage
	}
	return combat.ModeNormal
}
