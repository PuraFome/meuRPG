// Package lingering is what a concentration that outlives a combat is worked out from, over plain values: the cast that
// holds it, the game time it has left, and who may read it.
package lingering

import (
	"math"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// Holder is an effect or an area that a concentration holds in a combat.
type Holder struct {
	Caster   string // the combatant that concentrates; "" when the effect names none
	CastID   string // the effect's group, the area's cast
	SpellKey string
	On       string // the combatant the effect is on; "" for an area
	// EndsRound is the round that ends it; nil with no clock of its own.
	EndsRound *int32
}

// Cast is a concentration cast as the combat's events keep it.
type Cast struct {
	Found     bool // the combat has an event of it: it was cast (again) in this combat
	ID        string
	Round     int32
	SlotLevel int32
	SlotPact  bool
}

// Running is the character's running concentration cast as a combat ends; zero with none.
type Running struct {
	ID, SpellKey string
	Seconds      int32 // its whole time; 0 with none to count
	Since        int32 // the round its caster came into a running fight; 0 when it was there from the start
}

// Copy is the concentration one combatant holds as its combat ends: the id of its cast, what the cast holds and the time
// it has left. Carried says it is the running cast, brought into the combat and not cast again: it has its own time, and
// loses the rounds its caster fought.
type Copy struct {
	ID      string
	Carried bool
	Held    []Holder
	Time    Time
}

// CopyOf works out the concentration of caster on the spell from the holders of the combat.
func CopyOf(all []Holder, caster, spellKey string, running Running, cast Cast, round int32, spellSeconds int) Copy {
	carried := ""
	if running.SpellKey == spellKey && !cast.Found {
		carried = running.ID
	}
	held := Held(all, caster, spellKey, carried)
	k := Copy{ID: CastID(held, cast)}
	k.Carried = running.ID != "" && running.SpellKey == spellKey && CarriedOn(cast, k.ID, running.ID)
	if k.Carried {
		k.ID, spellSeconds, cast = running.ID, int(running.Seconds), Cast{Round: max(running.Since, 1)}
	}
	k.Held = Of(held, k.ID)
	k.Time = Left(k.Held, round, spellSeconds, cast)
	return k
}

// Held are the holders of the concentration of caster on the spell, with those of the cast carried (when not "").
func Held(all []Holder, caster, spellKey, carried string) []Holder {
	return slices.DeleteFunc(slices.Clone(all), func(h Holder) bool {
		return h.SpellKey != spellKey || (h.Caster != caster && (carried == "" || h.CastID != carried))
	})
}

// Of are the holders of one cast.
func Of(all []Holder, castID string) []Holder {
	return slices.DeleteFunc(slices.Clone(all), func(h Holder) bool { return h.CastID != castID })
}

// CastID is the id of the cast that holds the concentration: the group of what it holds, the event's cast when they are
// several; with nothing held, the event's ("" when there is none).
func CastID(held []Holder, cast Cast) string {
	if len(held) == 0 || slices.ContainsFunc(held, func(h Holder) bool { return h.CastID == cast.ID }) {
		return cast.ID
	}
	return held[0].CastID
}

// CarriedOn says the concentration the combatant holds at the end is the cast it brought into the combat: it was not cast
// again there.
func CarriedOn(cast Cast, id, carried string) bool {
	return id == carried || (id == "" && !cast.Found)
}

// Running is whether the holder still has time at the end of the round.
func (h Holder) Running(round int32) bool { return h.EndsRound == nil || *h.EndsRound > max(round, 1) }

// Timed is the game time the holders have left at the end of the round, 6 seconds a round, the longest of them; false when
// none has a clock.
func Timed(held []Holder, round int32) (seconds int32, timed bool) {
	for _, h := range held {
		if h.EndsRound != nil {
			timed = true
			seconds = max(seconds, (*h.EndsRound-max(round, 1))*rules.SecondsPerRound)
		}
	}
	return seconds, timed
}

// Left is the game time a concentration has left when its combat ends: that of what it holds; with no clock there, the
// spell's own time less the rounds since it was cast. nil is a spell with no time to count; over, that none is left.
func Left(held []Holder, round int32, spellSeconds int, cast Cast) Time {
	left, timed := Timed(held, round)
	if !timed {
		if spellSeconds <= 0 {
			return Time{}
		}
		since := max(round, 1) - max(cast.Round, 1)
		rest := spellSeconds - int(since)*int(rules.SecondsPerRound)
		left = int32(min(max(rest, 0), 1<<30))
	}
	if left <= 0 {
		return Time{Over: true}
	}
	return Time{Seconds: &left}
}

// Time is what a concentration has left as its combat ends: nil Seconds is a spell with no time to count.
type Time struct {
	Seconds *int32
	Over    bool
}

// rank orders times: none left, then a counted time, then one with nothing to count.
func (t Time) rank() int64 {
	switch {
	case t.Over:
		return 0
	case t.Seconds == nil:
		return math.MaxInt64
	}
	return int64(*t.Seconds)
}

// Longest is the place of the time that lasts the longest, the first of equals. An NPC's copies share one character, which
// concentrates on one spell out of a combat: this picks the copy whose cast goes on.
func Longest(times []Time) int {
	best := 0
	for i, t := range times {
		if t.rank() > times[best].rank() {
			best = i
		}
	}
	return best
}

// MayRead says a player is among those a cast is read by; nil names nobody and keeps nobody out.
func MayRead(readBy []string, userID string) bool {
	return readBy == nil || slices.Contains(readBy, userID)
}

// Readers is who reads a cast a combat left, among the players: of those of readBy, the ones the usual rule lets read it
// (everyone, or users), and the caster's own player ("" for an NPC).
func Readers(readBy []string, everyone bool, users []string, own string) []string {
	out := slices.DeleteFunc(slices.Clone(readBy), func(u string) bool { return !everyone && !slices.Contains(users, u) })
	if own != "" {
		out = append(out, own)
	}
	return out
}

// Union is the players of both, never nil: an empty list is nobody, and nil none kept. The slices given are not changed.
func Union(sofar, more []string) []string {
	out := append(append([]string{}, sofar...), more...)
	slices.Sort(out)
	return slices.Compact(out)
}
