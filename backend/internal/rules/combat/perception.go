package combat

import "slices"

// The sources of the light where the roller of a Perception check stands (SRD 5.1, "Vision and Light"), and what a
// player reads of each.
const (
	// SourcePerceptionInDim and SourcePerceptionInDark are the light where the roller of a Perception check stands: dim
	// light (or darkness seen through darkvision), and darkness it does not see through.
	SourcePerceptionInDim  = "perception_in_dim_light"
	SourcePerceptionInDark = "perception_in_darkness"
	// SourcePerceptionInCloud says the roller is inside a cloud it does not see through.
	SourcePerceptionInCloud = "perception_in_cloud"
)

// ForPlayer is the source as a player reads it: the light where their character stands says no more than the areas they
// are shown (RN-10).
func (s Source) ForPlayer() Source {
	switch s.Kind {
	case SourcePerceptionInDim, SourcePerceptionInDark, SourcePerceptionInCloud:
		if s.Against != "" {
			s.Kind, s.Against = s.Against, ""
		}
	}
	return s
}

// ForPlayers is the sources as a player reads them (Source.ForPlayer).
func ForPlayers(sources []Source) []Source {
	out := slices.Clone(sources)
	for i := range out {
		out[i] = out[i].ForPlayer()
	}
	return out
}
