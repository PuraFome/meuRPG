package play

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// castGuard is who is casting and the characters it is about, read in the
// transaction.
type castGuard struct {
	caster  link.Character
	targets []link.Character
	// stage are the NPCs on the stage now.
	stage map[string]bool
	// secret says a character the players do not see is in the cast.
	secret bool
}

// stageMap is the NPCs on the stage of the session: a player never learns an NPC's
// character ID (RN-20), so what a player names an NPC by is its place on the stage.
type stageMap struct {
	// byChar maps a character ID to its place's ID, and byEntry the other way.
	byChar, byEntry map[string]string
}

// stageViewer is the user whose sight of the stage counts: a player's, "" for the master.
func stageViewer(m authz.Membership) string {
	if m.Role == authz.RoleMaster {
		return ""
	}
	return m.UserID
}

// stageMapOf reads the stage of the session as the players see it: an NPC hidden from them is not on it
// (its casts are secret and it is no target a player can pick, RN-10). A player out of a scene open to only
// some players (userID) sees no stage at all; an empty userID is the master's.
func stageMapOf(ctx context.Context, q *playdb.Queries, sessionID, userID string) (stageMap, error) {
	if userID != "" {
		reads, err := q.PlayerReadsScene(ctx, playdb.PlayerReadsSceneParams{SessionID: sessionID, UserID: userID})
		if err != nil {
			return stageMap{}, fmt.Errorf("read who is in the scene: %w", err)
		}
		if !reads {
			return stageMap{byChar: map[string]string{}, byEntry: map[string]string{}}, nil
		}
	}
	rows, err := q.ListShownStage(ctx, sessionID)
	if err != nil {
		return stageMap{}, fmt.Errorf("list the stage: %w", err)
	}
	out := stageMap{byChar: make(map[string]string, len(rows)), byEntry: make(map[string]string, len(rows))}
	for _, r := range rows {
		out.byChar[r.CharacterID], out.byEntry[r.ID] = r.ID, r.CharacterID
	}
	return out, nil
}

// hiddenNPCsOf reads the NPCs on the stage the master hid from the players.
func hiddenNPCsOf(ctx context.Context, q *playdb.Queries, sessionID string) (map[string]bool, error) {
	rows, err := q.ListStage(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list the stage: %w", err)
	}
	out := map[string]bool{}
	for _, r := range rows {
		if r.Hidden {
			out[r.CharacterID] = true
		}
	}
	return out, nil
}

// stageOf reads the NPCs the players see on the stage of the session.
func stageOf(ctx context.Context, q *playdb.Queries, sessionID, userID string) (map[string]bool, error) {
	sm, err := stageMapOf(ctx, q, sessionID, userID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(sm.byChar))
	for id := range sm.byChar {
		out[id] = true
	}
	return out, nil
}

// guardCast reads the caster and the targets of a cast and checks who may cast for
// whom and pick whom (RN-10). The caster is a player's character (its player or the
// master casts) or an NPC (the master). A player picks the player characters and the
// NPCs on the stage; the master any living character but the NPCs kept for monsters.
// A character the caller may not pick is not found, as one that does not exist.
func (s *Service) guardCast(ctx context.Context, c *combatTx, m authz.Membership, casterID string, targetIDs []string) (castGuard, error) {
	g := castGuard{}
	sm, err := stageMapOf(ctx, c.q, c.session.ID, stageViewer(m))
	if err != nil {
		return g, err
	}
	targetIDs, viaStage := namedOnStage(sm, m.Role == authz.RoleMaster, targetIDs)
	ids := append([]string{casterID}, targetIDs...)
	chars, err := s.roster.CombatCharacters(ctx, c.tx, m.CampaignID, ids)
	if err != nil {
		return g, err
	}
	byID := make(map[string]link.Character, len(chars))
	for _, ch := range chars {
		byID[ch.ID] = ch
	}
	g.stage = make(map[string]bool, len(sm.byChar))
	for id := range sm.byChar {
		g.stage[id] = true
	}
	caster, ok := byID[casterID]
	if !ok || caster.CombatOnly {
		return g, errCharacterNotFound()
	}
	if err := mayCastFor(caster, m); err != nil {
		return g, err
	}
	g.caster = caster
	g.secret = !caster.Player && !g.stage[caster.ID]
	err = g.pickTargets(byID, targetIDs, viaStage, m.Role == authz.RoleMaster)
	return g, err
}

// namedOnStage turns what a player named an NPC by, its place on the stage, into the NPC's character
// ID (the character ID of an NPC is the master's, RN-20, and a player who sends it gets what a made-up
// one gets). It returns the IDs and which of them came through the stage. The master names characters.
func namedOnStage(sm stageMap, master bool, targetIDs []string) ([]string, map[string]bool) {
	viaStage := map[string]bool{}
	if master {
		return targetIDs, viaStage
	}
	targetIDs = slices.Clone(targetIDs)
	for i, id := range targetIDs {
		if ch, ok := sm.byEntry[id]; ok {
			targetIDs[i], viaStage[ch] = ch, true
		}
	}
	return targetIDs, viaStage
}

// mayCastFor checks the caller may cast for the character: its player or the master for a player's
// character, the master alone for an NPC (RN-10; a player's NPC is not found).
func mayCastFor(caster link.Character, m authz.Membership) error {
	master := m.Role == authz.RoleMaster
	switch {
	case caster.Player && !master && caster.PlayerUserID != m.UserID:
		return connect.NewError(connect.CodePermissionDenied, errors.New("only the character's player or the master may cast for it"))
	case !caster.Player && !master:
		return errCharacterNotFound() // an NPC is not a player's to cast for (RN-10)
	}
	return nil
}

// pickTargets adds the characters the cast is aimed at to the guard, and says the cast is secret when
// the master aims at an NPC the players do not see.
func (g *castGuard) pickTargets(byID map[string]link.Character, targetIDs []string, viaStage map[string]bool, master bool) error {
	for _, id := range targetIDs {
		t, ok := byID[id]
		if !ok || t.CombatOnly || (!t.Player && !master && !viaStage[t.ID]) {
			return errCharacterNotFound()
		}
		if !t.Player && !g.stage[t.ID] {
			g.secret = true // the master aims at an NPC the players do not see
		}
		g.targets = append(g.targets, t)
	}
	return nil
}

// freeToCast checks the caster has training in the armor it wears, is not in a beast form and is not in a combat.
// refusal is what the refusal of a combat says.
func (s *Service) freeToCast(ctx context.Context, c *combatTx, caster link.Character, refusal string) error {
	if caster.ArmorUntrained {
		return errCastingArmorNotProficient()
	}
	if caster.Player {
		now, err := s.vitals.GetVitalsTx(ctx, c.tx, c.session.CampaignID, caster.ID)
		if err != nil {
			return err
		}
		if err := noSpellsIn(now, caster.CastsInBeastForm); err != nil { // no spells in a beast form (MR-037)
			return err
		}
	}
	fighting, err := s.inCombat(ctx, c.q, c.session.ID, caster.ID)
	if err != nil {
		return err
	}
	if fighting {
		return errCasting(playv1.CastingBlockedReason_CASTING_BLOCKED_REASON_IN_COMBAT, refusal)
	}
	return nil
}

// mayCastNow checks the caster is not in a combat (it casts there), is not in a beast
// form and has no cast going.
func (s *Service) mayCastNow(ctx context.Context, c *combatTx, caster link.Character) error {
	if err := s.freeToCast(ctx, c, caster, "the character is in a combat: cast the spell there"); err != nil {
		return err
	}
	live, err := c.q.ListLiveSpellCastsOfCaster(ctx, caster.ID)
	if err != nil {
		return fmt.Errorf("list the caster's casts: %w", err)
	}
	if slices.ContainsFunc(live, func(r playdb.SpellCast) bool { return r.Status == castCasting }) {
		return errCasting(playv1.CastingBlockedReason_CASTING_BLOCKED_REASON_CAST_IN_PROGRESS, "the character is already casting a spell: finish it or interrupt it first")
	}
	return nil
}
