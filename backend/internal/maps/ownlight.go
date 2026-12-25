package maps

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/maps/mapsdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/vision"
)

// OwnLight is what the light where a character stands does to its Perception (package play's checks). The map is mapID,
// or the map of the scene point pointID when mapID is empty. The square is the character's combatant's in a combat
// running on that map, else its token's. A map without fog, or a character with no square on it, has nothing to say.
// It reads inside tx when the caller has one (nil: the pool).
func (s *Service) OwnLight(ctx context.Context, tx pgx.Tx, campaignID, mapID, pointID, characterID string) (vision.Obscurity, error) {
	q := queriesIn(s.queries, tx)
	if mapID == "" {
		point, err := q.GetScenePoint(ctx, mapsdb.GetScenePointParams{CampaignID: campaignID, ID: pointID})
		if errors.Is(err, pgx.ErrNoRows) {
			return vision.ObscurityNone, nil
		}
		if err != nil {
			return vision.ObscurityNone, fmt.Errorf("find the scene point: %w", err)
		}
		mapID = point.MapID
	}
	sg, err := s.sightOfMap(ctx, tx, campaignID, mapID)
	if err != nil || sg == nil {
		return vision.ObscurityNone, err
	}
	return sg.ownObscurity(characterID), nil
}

// sightOfMap is the sight of a map with fog as it is now, nil for a map without fog.
func (s *Service) sightOfMap(ctx context.Context, tx pgx.Tx, campaignID, mapID string) (*sight, error) {
	q := queriesIn(s.queries, tx)
	row, err := s.campaignMap(ctx, q, campaignID, mapID)
	if err != nil || !fogged(row) {
		return nil, err
	}
	size, err := q.GetMapGrid(ctx, mapsdb.GetMapGridParams{CampaignID: campaignID, ID: mapID})
	if err != nil {
		return nil, fmt.Errorf("read the map's grid: %w", err)
	}
	points, err := q.ListMapPoints(ctx, mapID)
	if err != nil {
		return nil, fmt.Errorf("list the points: %w", err)
	}
	tokens, err := q.ListMapTokens(ctx, mapID)
	if err != nil {
		return nil, fmt.Errorf("list the tokens: %w", err)
	}
	return s.newSight(ctx, tx, fogInputOfRow(row, size.ImageWidth, size.ImageHeight), points, tokens)
}

// ownObscurity is the least obscured the living character finds the squares it stands on: a creature of more than one
// square sees from any of them.
func (sg *sight) ownObscurity(characterID string) vision.Obscurity {
	at, ok := sg.stands[characterID]
	if !ok {
		return vision.ObscurityNone
	}
	for _, m := range sg.members {
		if m.CharacterID != characterID {
			continue
		}
		least := vision.ObscurityCloud
		for _, sq := range sg.seeing(spaceOrSquare(sg.spaces, characterID, at)) {
			least = min(least, sg.entry.lit.OwnObscurity(vision.Viewer{At: sq, Senses: m.Senses}))
		}
		return least
	}
	return vision.ObscurityNone
}
