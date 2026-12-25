package play

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
	"github.com/PuraFome/meuRPG/backend/internal/rules/vision"
)

// asPlayerReads sets, on the light's source and the check's hide, what the character's player reads of it: what holds
// without the areas their copy of the combat does not show (readsZone), or "Outra fonte" when only those obscure the
// character (vision.Told).
func (s *Service) asPlayerReads(ctx context.Context, tx pgx.Tx, campaignID, sessionID, characterID string, obscurity vision.Obscurity, light combat.Source, cm *checkMode) (combat.Source, error) {
	hidden, err := s.hiddenAreas(ctx, tx, campaignID, sessionID, characterID)
	if err != nil || len(hidden) == 0 {
		return light, err
	}
	shown, err := s.obscurityOf(context.WithValue(ctx, leftOutKey{}, hidden), tx, campaignID, sessionID, characterID)
	if err != nil {
		return light, err
	}
	if told, ofHidden := vision.Told(obscurity, shown); ofHidden {
		cm.hide = alsoHidden(cm.hide, func(src combat.Source) bool { return src == light })
	} else if told != obscurity {
		light.Against = ownLightSources[told]
	}
	return light, nil
}

// hiddenAreas are the areas of the running combat that change what is seen and that the character's player does not read.
func (s *Service) hiddenAreas(ctx context.Context, tx pgx.Tx, campaignID, sessionID, characterID string) ([]string, error) {
	q := s.queriesIn(tx)
	enc, cs, who, _, err := s.checkCombatant(ctx, q, sessionID, characterID)
	if err != nil || enc.ID == "" || enc.Status == statusEnded {
		return nil, err
	}
	zones, err := readZonesOf(ctx, q, enc.ID)
	if err != nil || len(zones) == 0 {
		return nil, err
	}
	v, err := s.playerViewerOf(ctx, tx, campaignID, characterID, enc, cs, who)
	if err != nil {
		return nil, err
	}
	var hidden []string
	for _, z := range zones {
		if _, ok := readsZone(z, cs, v); !ok && z.def.Sight != zonedef.SightNone {
			hidden = append(hidden, z.row.ID)
		}
	}
	return hidden, nil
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
