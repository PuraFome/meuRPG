package combat

import "slices"

// Fear is what the rules read about the source of a frightened creature's fear (SRD 5.1, Frightened). The zero value
// is a source the app does not keep: the disadvantage holds.
type Fear struct {
	// OutOfSight says no source of the fear is in the creature's line of sight.
	OutOfSight bool
	// Name is the source in sight, "" when none is recorded. Unread says whoever rolls does not see it (RN-10).
	Name   string
	Unread bool
}

// withFear is the sources with what c sees of its fear: a frightened creature's disadvantage on attacks and ability
// checks counts only while a source of the fear is in sight, and with no source kept (SRD 5.1, Frightened).
func withFear(sources []Source, c Creature) []Source {
	i := slices.IndexFunc(sources, func(src Source) bool {
		return src.Kind == SourceFrightenedAttacker || src.Kind == SourceFrightenedCheck
	})
	switch {
	case i < 0:
		return sources
	case c.Fear.OutOfSight:
		return slices.Delete(sources, i, i+1)
	}
	sources[i].Fear = c.Fear
	return sources
}
