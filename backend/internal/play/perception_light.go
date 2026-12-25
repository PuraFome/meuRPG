package play

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
	"github.com/PuraFome/meuRPG/backend/internal/rules/vision"
)

// The light in a Perception check that names no square (a scene's action, a group check, a puzzle's hint): it is read
// where the character stands (SRD 5.1, "Vision and Light"). A search for traps reads the squares it searches instead.

// OwnLightSource is a FogSource that says what the light where a character stands does to its Perception: the map is
// mapID, or the one of the scene point pointID when mapID is empty.
type OwnLightSource interface {
	OwnLight(ctx context.Context, tx pgx.Tx, campaignID, mapID, pointID, characterID string) (vision.Obscurity, error)
}

// ownLightSources are the circumstances each obscurity gives.
var ownLightSources = map[vision.Obscurity]string{
	vision.ObscurityDim:   combat.SourcePerceptionInDim,
	vision.ObscurityDark:  combat.SourcePerceptionInDark,
	vision.ObscurityCloud: combat.SourcePerceptionInCloud,
}

// checkModeInLight is checkModeOf of a check that names no square: an active Wisdom (Perception) check on a map with
// fog has disadvantage where the character is obscured, unless the master marked it as not relying on sight.
func (s *Service) checkModeInLight(ctx context.Context, tx pgx.Tx, campaignID, sessionID, characterID, skillKey, ability string, check, notBySight bool) (checkMode, error) {
	cm, err := s.checkModeOf(ctx, tx, campaignID, sessionID, characterID, skillKey, ability, check)
	if err != nil || !check || notBySight || skillKey != contestrule.SkillPercept {
		return cm, err
	}
	obscurity, err := s.obscurityOf(ctx, tx, campaignID, sessionID, characterID)
	if err != nil {
		return checkMode{}, fmt.Errorf("read the light where the character stands: %w", err)
	}
	if kind, ok := ownLightSources[obscurity]; ok {
		light, err := s.asPlayerReads(ctx, tx, campaignID, sessionID, characterID, obscurity, combat.Source{Kind: kind, Effect: combat.ModeDisadvantage}, &cm)
		if err != nil {
			return checkMode{}, fmt.Errorf("read the areas the player is shown: %w", err)
		}
		cm.Sources = append(slices.Clone(cm.Sources), light)
		cm.Mode = combat.Resolve(cm.Sources)
	}
	return cm, nil
}

// clearNotBySight takes the mark "Pela audição ou pelo olfato" off the actions of a player's copy of a scene.
func (v *sceneViewing) clearNotBySight() {
	for i := range v.scene.Actions {
		v.scene.Actions[i].NotBySight = false
	}
}

// obscurityOf reads the light on the map of the combat the character is in, or else on the map of the open scene. A
// combat with no map, and no open scene, say nothing.
func (s *Service) obscurityOf(ctx context.Context, tx pgx.Tx, campaignID, sessionID, characterID string) (vision.Obscurity, error) {
	if s.fog == nil {
		return vision.ObscurityNone, nil
	}
	lit, ok := s.fog.(OwnLightSource)
	if !ok { // cmd/api asserts that the maps module is one: the rule is never off in silence
		return vision.ObscurityNone, fmt.Errorf("the fog source %T does not say what the light does to a Perception check", s.fog)
	}
	q := s.queriesIn(tx)
	enc, _, _, inCombat, err := s.checkCombatant(ctx, q, sessionID, characterID)
	if err != nil {
		return vision.ObscurityNone, err
	}
	if inCombat {
		if enc.MapID == nil {
			return vision.ObscurityNone, nil
		}
		return lit.OwnLight(ctx, tx, campaignID, *enc.MapID, "", characterID)
	}
	point, err := q.GetOpenScenePoint(ctx, campaignID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && point == nil) {
		return vision.ObscurityNone, nil
	}
	if err != nil {
		return vision.ObscurityNone, err
	}
	return lit.OwnLight(ctx, tx, campaignID, "", *point, characterID)
}
