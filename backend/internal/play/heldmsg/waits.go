package heldmsg

import (
	"slices"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Window is an open reaction window: its id, its kind, its reactor, the contest it waits for ("" when it waits for none) and the
// key of the attack or spell that opened it.
type Window struct{ ID, Kind, Reactor, Contest, Key string }

// Fighter is what a question reads of a combatant. Down is a player's character at 0 hit points, Dying one that owes death saving
// throws, CannotAct a condition or effect that takes the actions away. Down and Dying are only read of a roller.
type Fighter struct{ Defeated, Down, Dying, CannotAct, InTurn bool }

// Scene is the combat as it is: its status ("setup", "active" or one that is over), the opportunity offers that wait, the open
// windows and the combatants that are in it, by id in lower case.
type Scene struct {
	Status   string
	Offers   []string
	Windows  []Window
	Fighters map[string]Fighter
}

// question is a held roll: the request it keeps and its roller's combatant ("" when it has none).
type question struct {
	request []byte
	roller  string
}

// waitsFor says, for each kind of held roll, whether a running combat still has what the question waits for.
var waitsFor = map[string]func(question, Scene) bool{
	"weapon_attack":      attackWaits,
	"spell_attack":       castWaits,
	"concentration_save": saveWindowWaits(func() windowRequest { return &playv1.ResolveConcentrationSaveRequest{} }),
	"effect_save":        saveWindowWaits(func() windowRequest { return &playv1.RollEffectSaveRequest{} }),
	"counterspell_check": saveWindowWaits(func() windowRequest { return &playv1.AnswerReactionRequest{} }),
	"mount_save":         mountSaveWaits,
	"contest_check":      contestWaits,
	"death_save":         func(q question, s Scene) bool { return s.fighter(q.roller).Dying },
	"initiative":         func(question, Scene) bool { return false }, // the combat began
	"scene_check":        always,
	"group_check":        always,
	"trap_search":        always,
	"hint_try":           always,
	"hide_check":         always,
	"npc_check":          always,
}

func always(question, Scene) bool { return true }

// Waits says whether the open question of a held roll of the kind still waits for something in the combat, and whether the kind
// was decided at all. A request that does not read names nothing, so the question stays.
func Waits(kind string, request []byte, roller string, s Scene) (waits, decided bool) {
	rule, decided := waitsFor[kind]
	switch {
	case !decided || s.Status == "setup":
		return true, decided
	case s.Status != "active" || (roller != "" && !s.stands(roller)):
		return false, true
	}
	return rule(question{request: request, roller: roller}, s), true
}

func (s Scene) fighter(id string) Fighter { return s.Fighters[strings.ToLower(id)] }

// stands says the combatant is in the combat and not defeated. An id that names nobody is not asked about.
func (s Scene) stands(id string) bool {
	f, in := s.Fighters[strings.ToLower(id)]
	return id == "" || (in && !f.Defeated)
}

func (s Scene) open(match func(Window) bool) bool { return slices.ContainsFunc(s.Windows, match) }

func (s Scene) openWindow(id string) bool {
	return s.open(func(w Window) bool { return strings.EqualFold(w.ID, id) })
}

// attackWaits says the weapon attack can still be made: its offer and its window wait, its target stands, and its roller is not
// down nor, on its own turn, unable to act (a reaction and a legendary action are refused for neither condition here: the offers
// and the windows go with a reactor that cannot react).
func attackWaits(q question, s Scene) bool {
	var req playv1.RollAttackRequest
	if proto.Unmarshal(q.request, &req) != nil {
		return true
	}
	offer, catch := req.GetOpportunityOfferId(), req.GetCatchWindowId()
	if offer != "" && !slices.ContainsFunc(s.Offers, func(id string) bool { return strings.EqualFold(id, offer) }) {
		return false
	}
	if (catch != "" && !s.openWindow(catch)) || !s.stands(req.GetTargetId()) {
		return false
	}
	offTurn := req.GetAsReaction() || offer != "" || catch != "" || req.GetLegendaryOption() != ""
	roller := s.fighter(q.roller)
	return !roller.Down && (offTurn || !roller.CannotAct)
}

// castWaits says the spell attack can still be cast: its targets stand, and either the READIED window that holds its spell is
// open or its caster is in the turn and able to act. A cast off the caster's turn is only the release of a readied spell.
func castWaits(q question, s Scene) bool {
	var req playv1.CastSpellRequest
	if proto.Unmarshal(q.request, &req) != nil {
		return true
	}
	if slices.ContainsFunc(req.GetTargets(), func(t *playv1.SpellTarget) bool { return !s.stands(t.GetCombatantId()) }) {
		return false
	}
	released := s.open(func(w Window) bool {
		return w.Kind == "readied" && strings.EqualFold(w.Reactor, req.GetCasterId()) && w.Key == req.GetSpellKey()
	})
	caster := s.fighter(q.roller)
	return released || (caster.InTurn && !caster.Down && !caster.CannotAct)
}

type windowRequest interface {
	proto.Message
	GetWindowId() string
}

// saveWindowWaits is the rule of a roll that answers a window by its id: a saving throw or a Counterspell.
func saveWindowWaits(empty func() windowRequest) func(question, Scene) bool {
	return func(q question, s Scene) bool {
		req := empty()
		return proto.Unmarshal(q.request, req) != nil || req.GetWindowId() == "" || s.openWindow(req.GetWindowId())
	}
}

// mountSaveWaits says a mount save window of the rider is open: its request names no window.
func mountSaveWaits(q question, s Scene) bool {
	var req playv1.RollMountSaveRequest
	if proto.Unmarshal(q.request, &req) != nil || req.GetRiderId() == "" {
		return true
	}
	return s.open(func(w Window) bool { return w.Kind == "mount_save" && strings.EqualFold(w.Reactor, req.GetRiderId()) })
}

// contestWaits reads a held contest, which keeps its request as an Any since both rolls wait as the same kind: the defender's
// waits while a window of its contest is open, the initiator's while its target stands and it can act.
func contestWaits(q question, s Scene) bool {
	var kept anypb.Any
	if proto.Unmarshal(q.request, &kept) != nil {
		return true
	}
	msg, err := kept.UnmarshalNew()
	if err != nil {
		return true
	}
	switch req := msg.(type) {
	case *playv1.RespondContestRequest:
		return s.open(func(w Window) bool { return strings.EqualFold(w.Contest, req.GetContestId()) })
	case *playv1.StartContestRequest:
		initiator := s.fighter(q.roller)
		return s.stands(req.GetTargetId()) && !initiator.Down && !initiator.CannotAct
	}
	return true
}
