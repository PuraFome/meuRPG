package play

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
	"github.com/PuraFome/meuRPG/backend/internal/rules/vision"
)

// A cloud and a magical Darkness that obscure the character may be areas its player's copy of the combat does not show
// (readsZone: the caster is one they do not see). The player then reads "Outra fonte" for the check's reason.

// unreadArea says an area of the running combat that obscures the character, of the obscurity's sort, is one its player
// does not read. A character that is not in the combat is judged against every area of the sort.
func (s *Service) unreadArea(ctx context.Context, tx pgx.Tx, campaignID, sessionID, characterID string, obscurity vision.Obscurity) (bool, error) {
	if obscurity != vision.ObscurityDark && obscurity != vision.ObscurityCloud {
		return false, nil
	}
	q := s.queriesIn(tx)
	enc, cs, who, inCombat, err := s.checkCombatant(ctx, q, sessionID, characterID)
	if err != nil || enc.ID == "" || enc.Status == statusEnded {
		return false, err
	}
	zones, err := readZonesOf(ctx, q, enc.ID)
	if err != nil {
		return false, err
	}
	covering := slices.DeleteFunc(zones, func(z *zone) bool {
		sort := vision.ObscurityNone
		switch z.def.Sight {
		case zonedef.SightNone:
		case zonedef.SightDark:
			sort = vision.ObscurityDark
		default:
			sort = vision.ObscurityCloud
		}
		return sort != obscurity || (inCombat && !spaceOf(cs, who).Any(z.has))
	})
	if len(covering) == 0 {
		return false, nil
	}
	v, err := s.playerViewerOf(ctx, tx, campaignID, characterID, enc, cs, who)
	if err != nil {
		return false, err
	}
	unread := func(z *zone) bool { _, ok := readsZone(z, cs, v); return !ok }
	if inCombat {
		return !slices.ContainsFunc(covering, func(z *zone) bool { return !unread(z) }), nil
	}
	return slices.ContainsFunc(covering, unread), nil
}

// playerViewerOf is the character's player as they read who casts an area, read inside tx: the master's hidden
// creatures and, on a map with fog, the ones in the dark to them. who is its combatant, when it has one.
func (s *Service) playerViewerOf(ctx context.Context, tx pgx.Tx, campaignID, characterID string, enc playdb.Encounter, cs []playdb.Combatant, who playdb.Combatant) (combatViewer, error) {
	v := viewerOf(authz.Membership{CampaignID: campaignID, UserID: conv.OrZero(who.UserID)}) // no role: never the master
	if who.UserID == nil {
		chars, err := s.roster.CombatCharacters(ctx, tx, campaignID, []string{characterID})
		if err != nil || len(chars) != 1 {
			return v, err
		}
		v.userID = chars[0].PlayerUserID
	}
	if enc.MapID == nil {
		return v, nil
	}
	sight, err := s.fog.CombatSight(ctx, tx, campaignID, *enc.MapID)
	if err != nil || sight == nil {
		return v, err
	}
	v.unseen = (&fogSight{sight: sight, rev: enc.Revision}).unseenFor(v.userID, cs)
	return v, nil
}

// alsoHidden hides what either of the two hides.
func alsoHidden(hide func(combat.Source) bool, more func(combat.Source) bool) func(combat.Source) bool {
	return func(src combat.Source) bool { return more(src) || (hide != nil && hide(src)) }
}
