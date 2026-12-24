package zonemove

import (
	"errors"
	"fmt"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
)

// ErrList is the refusal of a list of who is in an area that is too long or names a creature twice.
func ErrList() error {
	return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("list at most %d creatures, each once", zonedef.MaxListed))
}

// Listed is what a move without a map asks: who is in the new area, or the creature the sphere hits (Rammed).
type Listed struct {
	IDs       []string
	Rammed    string
	HasOrigin bool
	ByCaster  bool
}

// Read reads the list, and the creature the sphere hits, which is near it.
func (l Listed) Read(def zonedef.Def) (listed zonedef.Members, rammed []string, err error) {
	listed = zonedef.Members{}
	for _, id := range l.IDs {
		listed = append(listed, zonedef.Member{ID: id})
	}
	bad := func(msg string) error { return connect.NewError(connect.CodeInvalidArgument, errors.New(msg)) }
	switch {
	case l.HasOrigin:
		err = bad("a combat without a map has no origin: list who is in the area")
	case !l.ByCaster:
		err = bad("without a map the master sets who is in the area (SetSpellZoneMembers), or moves by_caster")
	case !listed.WellFormed():
		err = ErrList()
	case def.NearFt > 0 && len(listed) > 0, def.NearFt == 0 && l.Rammed != "":
		err = bad("the sphere takes rammed_id alone, every other area combatant_ids")
	case l.Rammed != "":
		rammed, listed = []string{l.Rammed}, listed.With(l.Rammed, true)
	}
	return listed, rammed, err
}

// Cost says whether the caster already spent what a move of an area costs, and the reason that refuses it.
func Cost(def zonedef.Def, actionUsed, bonusUsed bool) (bool, playv1.EncounterBlockedReason) {
	if def.Movement == playv1.SpellZoneMovement_SPELL_ZONE_MOVEMENT_BONUS_ACTION {
		return bonusUsed, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_BONUS_ACTION_USED
	}
	return actionUsed, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ACTION_USED
}
