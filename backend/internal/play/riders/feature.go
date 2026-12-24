package riders

import (
	"cmp"
	"slices"
	"strings"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The push, the pull or the lasting effect a feature offers on a hit (#869): a Warlock's Repelling Blast, or a feature of the table. The
// offer opens when the hit's damage lands and ends with its turn or with the undo of its hit.

// Feature is the kind of a feature's offer, Pull its second choice (Push is the first).
const (
	Feature = "feature"
	Pull    = "pull"
)

// May says who reads and who answers an offer: the master, and the attacker's player, except for a creature's rider and
// a reminder, which are the master's alone: what a stat block says is no player's to read (RN-10).
func May(kind string, master, ownsAttacker bool) bool {
	return master || (ownsAttacker && kind != Creature && kind != Reminder)
}

// Hit is what decides whether a hit whose damage landed offers a feature's push or pull.
type Hit struct {
	// Player says the attacker has a player, Seen that this player sees the target; an NPC's is the master's, who
	// sees every creature.
	Player, SameSide, Down, Seen bool
}

// Opens says the hit offers.
func Opens(h Hit) bool { return !h.SameSide && !h.Down && (!h.Player || h.Seen) }

// AttackOf is the sheet's attack line of the key. A spell with no line (a ray of CastSpell) is one of a spell, and a
// weapon the sheet does not hold (a caught one thrown back) is not.
func AttackOf(attacks []link.Attack, key string) link.Attack {
	if i := slices.IndexFunc(attacks, func(a link.Attack) bool { return a.Key == key }); i >= 0 {
		return attacks[i]
	}
	return link.Attack{Key: key, Spell: strings.HasPrefix(key, "spell:")}
}

// Row is an offer as hit_riders keeps it: Key is the rider's, Turn the turn it lasts and Pending its hit's damage.
type Row struct {
	Attacker, Target, Key, Turn, Pending, Choice string
	Used                                         bool
}

// OncePerTurn says the rider is spent for the turn once applied.
func OncePerTurn(r link.HitRider) bool { return r.Frequency != rules.ExtraDamageEachHit }

// Spent says the attacker applied the rider in the turn: a refusal spends nothing.
func Spent(rows []Row, attacker, key, turn string) bool {
	return slices.ContainsFunc(rows, func(r Row) bool {
		return r.Attacker == attacker && r.Key == key && r.Turn == turn && (r.Choice == Push || r.Choice == Pull || r.Choice == Apply)
	})
}

// HitNumber is which hit of the rider on the target in the turn the offer is of, from 1; rows are in the order they
// were opened.
func HitNumber(rows []Row, of Row) int32 {
	n := int32(1)
	for _, r := range rows {
		if r.Pending == of.Pending {
			break
		}
		if r.Attacker == of.Attacker && r.Target == of.Target && r.Key == of.Key && r.Turn == of.Turn {
			n++
		}
	}
	return n
}

// does is what the rider offers beside the refusal: the move, APPLY for a lasting effect, "" for neither.
func does(r link.HitRider) string {
	if r.EffectKey != "" {
		return cmp.Or(r.ForcedMove, Apply)
	}
	return r.ForcedMove
}

// FeatureChoice reads the answer to an offer that does forced (Push, Pull or Apply): that, or a refusal.
func FeatureChoice(forced string, in playv1.HitRiderChoice) (string, bool) {
	switch in {
	case playv1.HitRiderChoice_HIT_RIDER_CHOICE_DECLINE:
		return Decline, true
	case choiceProtos[forced]:
		return forced, true
	}
	return "", false
}

// Distance is how far an answer moves the target, of the most the rider does: unset is the whole length, else a
// step of 5 ft from 5 to it.
func Distance(maxFt int, asked *int32) (int, bool) {
	if asked == nil {
		return maxFt, true
	}
	ft := int(*asked)
	if ft < grid.FeetPerSquare || ft > maxFt || ft%grid.FeetPerSquare != 0 {
		return 0, false
	}
	return ft, true
}

// Offer is an open offer as its readers get it: id and attacker and target are the row's, r the sheet's rider.
func Offer(id string, row Row, r link.HitRider, rows []Row) *playv1.HitRiderOffer {
	return &playv1.HitRiderOffer{
		Id: id, Kind: playv1.HitRiderKind_HIT_RIDER_KIND_FEATURE, AttackerId: row.Attacker, TargetId: row.Target,
		ActionKey: r.Source, ActionNamePt: r.NamePT, HitId: row.Pending, HitNumber: HitNumber(rows, row),
		Choice: choiceProtos[does(r)], MaxFt: conv.Int32(r.ForcedMoveFt),
		SaveAbility: r.SaveAbility, SaveDc: conv.Int32(r.SaveDC),
	}
}

// Call is the answer to a feature's offer, checked against the sheet's rider: what it does and how far.
type Call struct {
	Rider  link.HitRider
	Choice string
	Feet   int
}

// Ability is the save the answer rolls, "" for a refusal or a rider with none.
func (c *Call) Ability() string {
	if c.Choice == Decline {
		return ""
	}
	return c.Rider.SaveAbility
}

// CallOf reads the answer to an offer of the rider; false for a choice or a distance the offer does not have.
func CallOf(r link.HitRider, choice playv1.HitRiderChoice, distanceFt *int32) (*Call, bool) {
	c, okChoice := FeatureChoice(does(r), choice)
	feet, okFeet := Distance(r.ForcedMoveFt, distanceFt)
	if does(r) == Apply && distanceFt != nil {
		okFeet = false
	}
	return &Call{Rider: r, Choice: c, Feet: feet}, does(r) != "" && okChoice && okFeet
}

// Live says an offer still counts in the turn: not answered and of it.
func (r Row) Live(turn string) bool { return !r.Used && r.Turn == turn }

// Offered are the riders a hit with the attack line opens an offer of: a once-a-turn one already applied by the
// attacker in the turn opens none.
func Offered(rs []link.HitRider, attack link.Attack, rows []Row, attacker, turn string) (out []link.HitRider) {
	for _, r := range rs {
		if does(r) != "" && r.OfferedBy(attack) && (!OncePerTurn(r) || !Spent(rows, attacker, r.Source, turn)) {
			out = append(out, r)
		}
	}
	return out
}
