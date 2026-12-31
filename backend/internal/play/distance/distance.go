// Package distance says how far a target is in a combat without a map (RN-25), where no square says
// it: the distances a caller may say for an attack, the one the attack is taken at, its feet for the
// rules, and what it does to who stands beside whom. Plain values only.
package distance

import (
	"errors"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/beside"
)

// The four distances, and the one nobody said.
const (
	unsaid  = playv1.AttackDistance_ATTACK_DISTANCE_UNSPECIFIED
	near    = playv1.AttackDistance_ATTACK_DISTANCE_BESIDE
	inReach = playv1.AttackDistance_ATTACK_DISTANCE_IN_REACH
	long    = playv1.AttackDistance_ATTACK_DISTANCE_LONG
	beyond  = playv1.AttackDistance_ATTACK_DISTANCE_BEYOND
)

const (
	// besideFt is how far "beside" goes, and pastFt the first step past it.
	besideFt, pastFt = 5, 5
	// leastReachFt is the least feet of "in reach": always past beside.
	leastReachFt = besideFt + pastFt
)

// The refusals of a distance. ErrNotBeside is a player's "beside" of a target that is not.
var (
	ErrNotBeside = errors.New("only the master says a target is beside for this attack")
	ErrNotFor    = errors.New("distance is not one this attack takes")
	ErrOnMap     = errors.New("distance is for a combat without a map")
)

// Attack is an attack as its distance reads it.
type Attack struct {
	Melee, Thrown bool
	// ReachFt is how far it is a melee attack, RangeFt its reach or normal range, LongFt its long range (0 for none).
	ReachFt, RangeFt, LongFt int
}

// asks says the attack has a distance to say: a melee attack of 5 ft has none.
func (a Attack) asks() bool { return !a.Melee || a.Thrown || a.RangeFt > besideFt }

// byNature says the attack is made from beside when nothing says otherwise: a melee attack of 5 ft, or a
// weapon thrown by one that reaches 5 ft.
func (a Attack) byNature() bool {
	return a.Melee && a.ReachFt <= besideFt && (a.Thrown || a.RangeFt <= besideFt)
}

func (a Attack) longest() int { return max(a.RangeFt, a.LongFt) }

// Feet is the distance in feet the rules read: the edge of its band.
func (a Attack) Feet(d playv1.AttackDistance) int32 {
	ft := besideFt
	switch d {
	case inReach:
		ft = max(a.RangeFt, leastReachFt)
	case long:
		ft = a.LongFt
	case beyond:
		ft = a.longest() + pastFt
	case unsaid, near:
	}
	return conv.Int32(ft)
}

// Options are the distances the caller may say, in the order the sheet shows them; nil when there is
// nothing to ask.
func (a Attack) Options(master bool) []*playv1.AttackDistanceOption {
	if !a.asks() {
		return nil
	}
	var out []*playv1.AttackDistanceOption
	add := func(d playv1.AttackDistance, from, to int) {
		out = append(out, &playv1.AttackDistanceOption{Distance: d, FromFt: conv.Int32(from), ToFt: conv.Int32(to)})
	}
	if master || a.byNature() {
		add(near, 0, besideFt)
	}
	add(inReach, 0, a.RangeFt)
	if a.LongFt > a.RangeFt {
		add(long, a.RangeFt, a.LongFt)
	}
	add(beyond, a.longest(), 0)
	return out
}

// Aim is the distance an attack is taken at.
type Aim struct {
	Is playv1.AttackDistance
	Ft int32
	// Said says the master named the distance: it alone takes a pair apart.
	Said bool
}

// Beyond says the attack cannot reach.
func (m Aim) Beyond() bool { return m.Is == beyond }

var keys = map[playv1.AttackDistance]string{near: "beside", inReach: "in_reach", long: "long", beyond: "beyond"}

// Key is the distance as an event keeps it, "" for none.
func (m Aim) Key() string { return keys[m.Is] }

// Ask is what a call says of the distance, and who says it.
type Ask struct {
	Said playv1.AttackDistance
	// Master says the master's rules hold for the call; Beside that the two are beside each other now.
	Master, Beside bool
	// OnMap says the squares say the distance, and Self that the target is the attacker, who is asked nothing.
	OnMap, Self bool
	// Replay says the request is one the server kept: a distance it holds is judged no more.
	Replay bool
}

// A held action keeps the distance it was taken at in the request's own field, as a number below zero,
// which no call may send: what was taken, what was sent, whether the master said it and, for a spell
// twinned, what was taken for its second target.
const sentUnit, saidBit, twinUnit = 8, 64, 128

// Keep is what the hold keeps for a request that sent said. A number already kept stays.
func Keep(said playv1.AttackDistance, aim, twin Aim) playv1.AttackDistance {
	if said < 0 || aim.Is == unsaid {
		return said
	}
	n := int32(aim.Is) + sentUnit*int32(said) + twinUnit*int32(twin.Is)
	if aim.Said {
		n += saidBit
	}
	return playv1.AttackDistance(-n)
}

// Sent is the distance the call sent, of a number a hold may have kept.
func Sent(v playv1.AttackDistance) playv1.AttackDistance {
	if v >= 0 {
		return v
	}
	return (-v / sentUnit) % sentUnit
}

// Twin is what a hold kept for the second target of a twinned spell, as a kept number.
func Twin(v playv1.AttackDistance) playv1.AttackDistance {
	if v >= 0 {
		return unsaid
	}
	return v / twinUnit
}

// Held is the distance a hold kept, which nothing judges again. True for any negative number: only numbers the server kept reach it.
func (a Attack) Held(v playv1.AttackDistance) (Aim, bool) {
	if v >= 0 {
		return Aim{}, false
	}
	is := -v % sentUnit
	return Aim{Is: is, Ft: a.Feet(is), Said: -v&saidBit != 0}, true
}

// Take is the distance an attack is taken at, or the refusal of what was said. The zero Aim on a map and on
// the attacker itself.
func (a Attack) Take(ask Ask) (Aim, error) {
	switch {
	case ask.OnMap && ask.Said != unsaid && (!ask.Replay || ask.Said > 0):
		return Aim{}, ErrOnMap
	case ask.OnMap || ask.Self:
		return Aim{}, nil
	}
	if aim, kept := a.Held(ask.Said); kept && ask.Replay {
		return aim, nil
	}
	is, err := a.taken(ask)
	if err != nil {
		return Aim{}, err
	}
	return Aim{Is: is, Ft: a.Feet(is), Said: ask.Said != unsaid && ask.Master}, nil
}

func (a Attack) taken(ask Ask) (playv1.AttackDistance, error) {
	switch ask.Said {
	case unsaid:
		if ask.Beside || a.byNature() {
			return near, nil
		}
		return inReach, nil
	case near:
		if ask.Master || ask.Beside || a.byNature() {
			return near, nil
		}
		return unsaid, ErrNotBeside
	case inReach, long:
		if !a.asks() || (ask.Said == long && a.LongFt <= a.RangeFt) {
			return unsaid, ErrNotFor
		}
		if ask.Beside && !ask.Master { // leaving would lift the player's own disadvantage
			return near, nil
		}
		return ask.Said, nil
	case beyond:
		return beyond, nil
	}
	return unsaid, ErrNotFor
}

// Reading is how an attack rolls from a distance.
type Reading struct {
	Mode          playv1.RollMode
	Sources       []*playv1.AdvantageSource
	CriticalOnHit bool
	// Without is the mode without the master's mark, UNSPECIFIED when the mark changes nothing.
	Without playv1.RollMode
}

// Entries are how the attack rolls against one target from each distance the caller may say. A player
// whose target is beside them has that one; a player's "beyond" has nothing to roll.
func (a Attack) Entries(master, isBeside bool, read func(ft int32) Reading) []*playv1.TargetAtDistance {
	var out []*playv1.TargetAtDistance
	options := a.Options(master)
	if isBeside && !master && options != nil {
		options = []*playv1.AttackDistanceOption{{Distance: near}}
	}
	for _, o := range options {
		d := o.GetDistance()
		r := Reading{Mode: playv1.RollMode_ROLL_MODE_NORMAL}
		if master || d != beyond {
			r = read(a.Feet(d))
		}
		out = append(out, &playv1.TargetAtDistance{Distance: d, RollMode: r.Mode, Sources: r.Sources, CriticalOnHit: r.CriticalOnHit, ModeWithoutMark: r.Without})
	}
	return out
}

// Between is who stands beside whom for one roll and the feet it is read at: the distance taken, which also
// says whether the two are beside each other, and with none the pair as it stands.
func Between(stored beside.State, a, b string, takenFt int32) (state beside.State, ft int32, known bool) {
	switch {
	case takenFt > 0:
		return stored.With(a, b, takenFt <= besideFt), takenFt, true
	case stored.Has(a, b):
		return stored, besideFt, true
	}
	return stored, 0, false
}

// Unsaid is the feet the attack is read at when nothing is said of the distance.
func (a Attack) Unsaid(isBeside bool) int32 {
	aim, _ := a.Take(Ask{Beside: isBeside}) // nothing said is never refused
	return aim.Ft
}

// Target is one target of an attack and the distance it was taken at.
type Target struct {
	ID  string
	Aim Aim
}

// Marks is what an attack says of who stands beside whom, hit or miss: from beside puts the two
// together, and a farther distance the master said takes them apart. Nil when it says nothing.
func Marks(stored beside.State, attacker string, targets []Target) *beside.Fact {
	var on []string
	var off []beside.Pair
	for _, t := range targets {
		switch {
		case t.Aim.Is == near:
			on = append(on, t.ID)
		case t.Aim.Said && stored.Has(attacker, t.ID):
			off = append(off, beside.Pair{attacker, t.ID})
		}
	}
	f := stored.Melee(attacker, on)
	if off != nil {
		if f == nil {
			f = &beside.Fact{}
		}
		f.Off = off
	}
	return f
}
