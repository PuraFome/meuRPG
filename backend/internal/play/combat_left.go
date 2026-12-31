package play

import (
	"context"
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// listsOf puts on into the lists read once its combatants are: the next round's order, and Encounter.left_characters
// (#1662): each character once, in the order of the last leaves. The master gets all, a player only their own, the table
// screen (no user) none (RN-10). Read while the fight runs and, by the master, once it ended (who gets XP).
func (s *Service) listsOf(ctx context.Context, d *encounterData, v combatViewer, into *playv1.Encounter) error {
	into.NextRoundIds = d.nextRoundIDs(into.Combatants)
	if v.userID == "" || d.enc.Status != statusActive && (d.enc.Status != statusEnded || !v.runsFight()) {
		return nil
	}
	rows, err := s.queries.ListCombatantRemovals(ctx, &d.enc.ID)
	if err != nil {
		return s.dbError(ctx, "list the removals", err)
	}
	var out []*playv1.LeftCharacter
	for _, r := range rows {
		ev, err := readEvent(r.Payload)
		if err != nil {
			return s.dbError(ctx, "read a removal", err)
		}
		if ev.LeftCharacter == "" || !v.runsFight() && !v.owns(playdb.Combatant{UserID: ev.LeftUser}) {
			continue
		}
		out = slices.DeleteFunc(out, func(l *playv1.LeftCharacter) bool { return l.CharacterId == ev.LeftCharacter })
		if !slices.ContainsFunc(d.cs, func(c playdb.Combatant) bool { return c.Kind == kindPlayer && c.CharacterID == ev.LeftCharacter }) {
			out = append(out, &playv1.LeftCharacter{CharacterId: ev.LeftCharacter, Label: ev.Left, Creatures: ev.LeftWith})
		}
	}
	into.LeftCharacters = out
	return nil
}
