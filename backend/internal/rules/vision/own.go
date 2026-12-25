package vision

import "github.com/PuraFome/meuRPG/backend/internal/rules/grid"

// Obscurity is what the light on a viewer's own square does to a Perception check that relies on sight (SRD 5.1,
// "Vision and Light").
type Obscurity uint8

// The obscurities, from the least to the most.
const (
	// ObscurityNone: the viewer sees its own surroundings normally.
	ObscurityNone Obscurity = iota
	// ObscurityDim: they are lightly obscured to it: dim light, or darkness seen through darkvision.
	ObscurityDim
	// ObscurityDark: it is in darkness it does not see through.
	ObscurityDark
	// ObscurityCloud: it is in a cloud it does not see through.
	ObscurityCloud
)

// Told is the obscurity whose reason a player reads for a check: holds is what obscures the character, shown what would
// with only the areas the player is shown. What they are shown is the reason whenever it obscures by itself; ofHidden
// says an area they are not shown is what makes the difference, so that they read none of the reasons.
func Told(holds, shown Obscurity) (told Obscurity, ofHidden bool) {
	switch {
	case holds == ObscurityNone:
		return ObscurityNone, false
	case shown == ObscurityNone:
		return holds, true
	}
	return shown, false
}

// OwnObscurity reads the viewer's own square. A cloud on it is what counts, and only blindsight sees through it.
// Otherwise blindsight and truesight take it all away; darkvision sees dim light as
// bright and darkness as dim, but sees nothing through magical darkness; devil's sight sees through any darkness.
func (l *Lit) OwnObscurity(v Viewer) Obscurity {
	s := v.Senses
	if !l.g.Contains(v.At) || s.BlindsightFt > 0 {
		return ObscurityNone
	}
	if l.inCloud(v.At) {
		return ObscurityCloud
	}
	if s.TruesightFt > 0 {
		return ObscurityNone
	}
	switch l.LightAt(v.At) {
	case grid.Bright:
		return ObscurityNone
	case grid.Dim:
		if s.DarkvisionFt > 0 {
			return ObscurityNone
		}
		return ObscurityDim
	}
	switch {
	case s.DevilsSightFt > 0:
		return ObscurityNone
	case s.DarkvisionFt > 0 && !l.inMagicDark(v.At):
		return ObscurityDim
	}
	return ObscurityDark
}
