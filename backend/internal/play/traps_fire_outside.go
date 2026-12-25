package play

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"uuid"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	maplink "github.com/PuraFome/meuRPG/backend/internal/maps/link"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/platform/db"
	"github.com/PuraFome/meuRPG/backend/internal/play/critrule"
	"github.com/PuraFome/meuRPG/backend/internal/play/floors"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/shaping"
	"github.com/PuraFome/meuRPG/backend/internal/play/traprolls"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// tokensOn is where the map's tokens stand, in squares, with the characters that
// live (a dead character's token stays on the map and is never caught).
func (s *Service) tokensOn(ctx context.Context, campaignID, mapID string) (map[string]grid.Square, []link.Character, map[string]grid.Square, error) {
	g, err := s.maps.MapGrid(ctx, nil, campaignID, mapID)
	if err != nil {
		return nil, nil, nil, err
	}
	tokens, err := s.maps.MapTokens(ctx, nil, mapID)
	if err != nil {
		return nil, nil, nil, err
	}
	if !g.OK() {
		return nil, nil, nil, nil
	}
	gr := grid.Grid{Columns: int(g.Columns), Rows: int(g.Rows)}
	at := map[string]grid.Square{}
	creatureAt := map[string]grid.Square{} // the creatures' tokens, by creature
	ids := make([]string, 0, len(tokens))
	for _, t := range tokens {
		sq := gr.SquareOf(int(t.XBP), int(t.YBP))
		if t.CreatureID != "" {
			creatureAt[t.CreatureID] = sq
			continue
		}
		at[t.CharacterID] = sq
		ids = append(ids, t.CharacterID)
	}
	living, err := s.roster.CombatCharacters(ctx, nil, campaignID, ids)
	if err != nil {
		return nil, nil, nil, err
	}
	return at, living, creatureAt, nil
}

// creaturesInArea are the live creatures of the party whose tokens stand in the trap's
// area (MR-035, MR-037): a creature put there earlier is caught like a character.
func (s *Service) creaturesInArea(ctx context.Context, campaignID string, creatureAt map[string]grid.Square, trap maplink.Trap) ([]maplink.MapCreature, error) {
	var inArea []string
	for id, sq := range creatureAt {
		if trap.Covers(sq) {
			inArea = append(inArea, id)
		}
	}
	if len(inArea) == 0 {
		return nil, nil
	}
	party, err := s.roster.CombatParty(ctx, nil, campaignID)
	if err != nil {
		return nil, err
	}
	ownerIDs := make([]string, 0, len(party))
	for _, o := range party {
		if o.Player {
			ownerIDs = append(ownerIDs, o.ID)
		}
	}
	var found []link.Creature
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		found, err = s.roster.CharacterCreatures(ctx, tx, campaignID, ownerIDs)
		return err
	})
	if err != nil {
		return nil, err
	}
	var out []maplink.MapCreature
	for _, c := range found {
		if slices.Contains(inArea, c.ID) {
			out = append(out, maplink.MapCreature{ID: c.ID, OwnerCharacterID: c.CharacterID, OwnerUserID: c.OwnerUserID, Name: c.Name, MonsterKey: c.MonsterKey})
		}
	}
	slices.SortFunc(out, func(a, b maplink.MapCreature) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

// outsideFiring is a firing outside a combat: what it asks, and what its transaction leaves.
type outsideFiring struct {
	campaignID  string
	actorUserID string
	key         string
	hash        *string
	trap        maplink.Trap
	caught      []link.Character
	creatures   []maplink.MapCreature
	manual      bool
	extend      string

	fired    *trapFireEvent
	firingID string
	repeated bool
}

// fireOutsideCombat fires the trap while no combat runs on its map, in a
// transaction of the open session (Service.tx), which tells the streams once it is saved,
// and returns the firing and whether it was a retry. key
// is "" for a firing nobody retries (a token landing); targetIDs are characters
// with tokens on the map, nil for every character in the area (an empty, non-nil
// list catches none: a creature's token dropped into a trap that picks its targets by
// hand); creatures are the creature tokens that are caught as well.
func (s *Service) fireOutsideCombat(ctx context.Context, campaignID, actorUserID, key string, hash *string, trap maplink.Trap, targetIDs []string, creatures []maplink.MapCreature, manual bool, extend string) (*trapFireEvent, string, bool, error) {
	caught, creatures, err := s.outsideCaught(ctx, campaignID, trap, targetIDs, creatures)
	if err != nil {
		return nil, "", false, err
	}
	if s.afterTrapRead != nil {
		s.afterTrapRead() // a test starts a combat here
	}
	f := &outsideFiring{campaignID: campaignID, actorUserID: actorUserID, key: key, hash: hash, trap: trap, caught: caught, creatures: creatures, manual: manual, extend: extend}
	err = s.txOpen(ctx, campaignID, func(tx pgx.Tx, h *hints, session playdb.GameSession) error {
		return s.fireOutsideTx(ctx, tx, h, session, f)
	})
	if errors.Is(err, maplink.ErrTrapNotArmed) {
		return nil, "", false, errTrapNotArmed()
	}
	return f.fired, f.firingID, f.repeated, err
}

// outsideCaught reads who a firing outside a combat catches: the characters whose tokens stand in
// the area (or the ones named), and the creatures, which are the ones given and, for a firing that
// picks everyone in the area, the ones already standing there.
func (s *Service) outsideCaught(ctx context.Context, campaignID string, trap maplink.Trap, targetIDs []string, creatures []maplink.MapCreature) ([]link.Character, []maplink.MapCreature, error) {
	at, living, creatureAt, err := s.tokensOn(ctx, campaignID, trap.MapID)
	if err != nil {
		return nil, nil, err
	}
	if targetIDs == nil {
		// Everyone in the area: the creatures already standing there too, besides the one just dropped.
		inArea, err := s.creaturesInArea(ctx, campaignID, creatureAt, trap)
		if err != nil {
			return nil, nil, err
		}
		for _, c := range inArea {
			if !slices.ContainsFunc(creatures, func(o maplink.MapCreature) bool { return o.ID == c.ID }) {
				creatures = append(creatures, c)
			}
		}
	}
	caught := shaping.CharactersCaught(living, at, trap, targetIDs)
	for _, id := range targetIDs {
		if !slices.ContainsFunc(caught, func(ch link.Character) bool { return ch.ID == id }) {
			return nil, nil, connect.NewError(connect.CodeInvalidArgument, errors.New("target_ids must be characters with a token on the trap's map"))
		}
	}
	return caught, creatures, nil
}

// fireOutsideTx is a firing outside a combat inside its transaction (the session is locked): a retry answers with the
// firing it made and tells it again, else the trap fires, its event is written and the streams are told.
func (s *Service) fireOutsideTx(ctx context.Context, tx pgx.Tx, h *hints, session playdb.GameSession, f *outsideFiring) error {
	q := s.queries.WithTx(tx)
	f.fired, f.firingID, f.repeated = nil, "", false
	if done, err := f.replay(ctx, q, session.ID); err != nil || done {
		if done && err == nil {
			h.replay() // the first call may have died before it told the streams
			s.tellFiredOutside(h, f.campaignID, f.fired)
		}
		return err
	}
	if err := refuseFiringBesideCombat(ctx, q, session.ID, f.trap.MapID); err != nil {
		return err
	}
	c, err := s.openTx(ctx, combatTx{tx: tx, q: q, session: session, now: s.now(), actorUserID: f.actorUserID, hash: f.hash, hints: h})
	if err != nil {
		return err
	}
	if f.fired, err = s.fireOutside(ctx, c, f.trap, f.caught, f.creatures, f.manual, f.extend); err != nil {
		return err
	}
	var keyPtr *string
	if f.key != "" {
		keyPtr = &f.key
	}
	if f.firingID, err = insertSceneEvent(ctx, c, eventTrapTriggered, &f.actorUserID, keyPtr, actionEvent{Trap: f.fired}); err != nil {
		return err
	}
	s.tellFiredOutside(h, f.campaignID, f.fired)
	return nil
}

// replay finds the firing the key made already, and answers with it: the same firing asked the same way.
func (f *outsideFiring) replay(ctx context.Context, q *playdb.Queries, sessionID string) (bool, error) {
	if f.key == "" {
		return false, nil
	}
	done, err := q.GetSessionEventByIdempotencyKey(ctx, playdb.GetSessionEventByIdempotencyKeyParams{GameSessionID: sessionID, IdempotencyKey: &f.key})
	switch {
	case err == nil:
		if done.Kind != eventTrapTriggered || hashDiffers(done.IdempotencyHash, f.hash) {
			return false, errKeyReused()
		}
		var ev actionEvent
		if err := json.Unmarshal(done.Payload, &ev); err != nil {
			return false, fmt.Errorf("decode the event of %s: %w", done.ID, err)
		}
		f.fired, f.firingID, f.repeated = ev.Trap, done.ID, true
		return true, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return false, fmt.Errorf("find the event of this idempotency key: %w", err)
	}
	return false, nil
}

// refuseFiringBesideCombat checks, under the session's lock, that no combat runs on the trap's
// map. What was read before the lock may be stale: a combat that began since is the one the trap
// fires in, and a firing outside one must not land beside it.
func refuseFiringBesideCombat(ctx context.Context, q *playdb.Queries, sessionID, mapID string) error {
	enc, err := q.GetLatestEncounter(ctx, sessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // no combat at all
	}
	if err != nil {
		return fmt.Errorf("find the session's combat: %w", err)
	}
	switch {
	case enc.Status == statusEnded:
	case isTheatre(enc):
		return errNeedsAMap() // a combat without a map has no traps (RN-25)
	case enc.MapID != nil && *enc.MapID == mapID:
		return errCombatBegan()
	}
	return nil
}

// fireOutside resolves the trap against characters, inside the transaction: the
// trap is triggered, the effect rolled, and the damage to a player's character
// waits for the master in trap_damages. An NPC has no hit points stored outside a
// combat: its damage is only in the event. Conditions are a reminder in it.
func (s *Service) fireOutside(ctx context.Context, c *combatTx, trap maplink.Trap, caught []link.Character, creatures []maplink.MapCreature, manual bool, extend string) (*trapFireEvent, error) {
	ev := &trapFireEvent{PointID: trap.PointID, MapID: trap.MapID, Manual: manual, ExtendsID: extend}
	prev, err := s.triggerFiredTrap(ctx, c, trap, ev)
	if err != nil {
		return nil, err
	}
	effect := prev.Spec.GetEffect()
	targets, err := s.outsideTargets(ctx, c, effect, caught, creatures)
	if err != nil {
		return nil, err
	}
	outcomes, err := traprolls.Resolve(effect, targets, critrule.RuleOf(c.rules), s.trapD20, s.trapDice, s.trapExtraDice)
	if err != nil {
		return nil, err
	}
	if err := s.spendTrapDice(ctx, c, outcomes); err != nil {
		return nil, err
	}
	fireID := uuid.New().String()
	for i, o := range outcomes {
		ch, character := shaping.OutsideWho(caught, creatures, i)
		cc, err := s.caughtOutside(ctx, c, trap.PointID, fireID, ch, character, o)
		if err != nil {
			return nil, err
		}
		ev.Caught = append(ev.Caught, cc)
	}
	return ev, nil
}

// outsideTargets works out what the arithmetic needs of each creature caught outside a combat: the
// characters first, then the creatures, which have no hit points stored either, so their part is
// only the line, as an NPC's.
func (s *Service) outsideTargets(ctx context.Context, c *combatTx, effect *rulesv1.TrapEffect, caught []link.Character, creatures []maplink.MapCreature) ([]trapTarget, error) {
	ability := traprolls.SaveAbility(effect)
	targets := make([]trapTarget, len(caught)+len(creatures))
	for i, ch := range caught {
		t, err := s.outsideCharacterTarget(ctx, c, effect, ability, ch)
		if err != nil {
			return nil, err
		}
		targets[i] = t
	}
	for j, cr := range creatures {
		t, err := s.outsideCreatureTarget(ctx, c, effect, ability, cr)
		if err != nil {
			return nil, err
		}
		targets[len(caught)+j] = t
	}
	return targets, nil
}

// outsideCharacterTarget is a character caught outside a combat: its armor class when the trap
// attacks, and its saving throw when it asks one.
func (s *Service) outsideCharacterTarget(ctx context.Context, c *combatTx, effect *rulesv1.TrapEffect, ability string, ch link.Character) (trapTarget, error) {
	campaignID := c.session.CampaignID
	t := trapTarget{ID: ch.ID}
	creature, hide, err := s.outsideTrapCreature(ctx, c.tx, campaignID, ch.ID)
	if err != nil {
		return trapTarget{}, err
	}
	if traprolls.NeedsAC(effect) {
		attack := combat.AttackMode(combat.AttackScene{Target: creature, Ranged: true, AttackerNeedsNoSight: true}) // a trap relies on no sight
		t.AttackSources, t.AttackMode, t.Hide = attack.Sources, combat.Resolve(attack.Sources), hide
		sheet, err := s.roster.CombatSheet(ctx, c.tx, campaignID, ch.ID)
		if err != nil {
			return trapTarget{}, err
		}
		if t.ArmorClass, err = s.armorWithSpells(ctx, c.q, campaignID, ch.ID, sheet.ArmorClass); err != nil {
			return trapTarget{}, err
		}
	}
	if ability == "" {
		return t, nil
	}
	save, err := s.roster.CombatSave(ctx, c.tx, campaignID, ch.ID, ability)
	if err != nil {
		return trapTarget{}, err
	}
	bonus, err := s.outsideSaveBonus(ctx, c.tx, ch.ID, ability)
	if err != nil {
		return trapTarget{}, err
	}
	t.Save, t.SaveKnown = save.Bonus+bonus, save.Known
	if t.SaveDice, err = s.outsideSaveDice(ctx, c.tx, ch.ID); err != nil {
		return trapTarget{}, err
	}
	traits, err := s.outsideTraits(ctx, c.tx, campaignID, ch)
	if err != nil {
		return trapTarget{}, err
	}
	creature.Evasion = traits.Evasion
	t.Lucky, t.Facts, t.SaveFloor = traits.Lucky, creature, floors.For(traits, rules.RollAppliesSave, false)
	t.SaveAuto = combat.AutoFailsSave(creature, ability)
	return t, nil
}

// outsideCreatureTarget is a creature caught outside a combat: its armor class when the trap
// attacks, and its saving throw when it asks one.
func (s *Service) outsideCreatureTarget(ctx context.Context, c *combatTx, effect *rulesv1.TrapEffect, ability string, cr maplink.MapCreature) (trapTarget, error) {
	campaignID := c.session.CampaignID
	t := trapTarget{ID: cr.ID}
	if traprolls.NeedsAC(effect) {
		sheet, ok, err := s.roster.CreatureSheet(ctx, c.tx, campaignID, cr.ID, cr.MonsterKey, "")
		if err != nil {
			return trapTarget{}, err
		}
		if !ok {
			return trapTarget{}, errCombatantNotFound()
		}
		t.ArmorClass = sheet.ArmorClass
	}
	if ability != "" {
		save, err := s.roster.CreatureSave(ctx, c.tx, campaignID, cr.ID, cr.MonsterKey, ability)
		if err != nil {
			return trapTarget{}, err
		}
		t.Save, t.SaveKnown = save.Bonus, save.Known
	}
	return t, nil
}

// caughtOutside is what the trap did to one creature outside a combat.
func (s *Service) caughtOutside(ctx context.Context, c *combatTx, pointID, fireID string, ch link.Character, character string, o trapOutcome) (trapCaughtEvent, error) {
	cc := trapCaughtEvent{Target: ch.ID, Character: character, Player: ch.Player, Conditions: o.Conditions, Saves: savesEventOf(o.Saves)}
	for _, a := range o.Attacks {
		cc.Attacks = append(cc.Attacks, trapAttackEventOf(a, o.Target))
	}
	for _, d := range o.Damages {
		if d.Amount <= 0 && !d.Half {
			continue
		}
		de, err := s.damageOutside(ctx, c, pointID, fireID, ch, d)
		if err != nil {
			return trapCaughtEvent{}, err
		}
		cc.Damages = append(cc.Damages, de)
	}
	return cc, nil
}

// damageOutside records one damage part for a creature outside a combat: a player's character's
// waits for the master as a trap damage; an NPC's, or a creature's, is only the line, applied.
func (s *Service) damageOutside(ctx context.Context, c *combatTx, pointID, fireID string, ch link.Character, d traprolls.DamageRoll) (trapDamageEvent, error) {
	de := trapDamageEventOf(d)
	de.damageHit = damageHit{Target: ch.ID, Amount: conv.Int32(d.Amount), Half: d.Half}
	if !ch.Player {
		de.Applied = true // an NPC outside a combat has no hit points: the line says what it took
		return de, nil
	}
	row, err := c.q.InsertTrapDamage(ctx, playdb.InsertTrapDamageParams{
		GameSessionID: c.session.ID, TrapPointID: pointID, FireID: fireID, CharacterID: ch.ID, Critical: d.Critical,
		DiceCount: de.DiceCount, DiceSides: de.DiceSides, DiceBonus: de.Bonus, DamageType: d.DamageType, Faces: de.Faces,
		RollTotal: de.RollTotal, Half: d.Half, Amount: de.Amount, CreatedAt: c.now, CriticalMax: de.CriticalMax,
	})
	if err != nil {
		return trapDamageEvent{}, fmt.Errorf("open the trap's damage: %w", err)
	}
	de.Pending = row.ID
	return de, nil
}

// outsideTraits are the traits of the character a trap caught outside a combat: whether it is a
// halfling player's character, whose 1 on a saving throw the app rolls again by itself
// (combat_lucky.go), and whether it has Evasion. An NPC has neither, and its sheet is not read.
func (s *Service) outsideTraits(ctx context.Context, tx pgx.Tx, campaignID string, ch link.Character) (link.Traits, error) {
	if !ch.Player {
		return link.Traits{}, nil
	}
	sheet, err := s.roster.CombatSheet(ctx, tx, campaignID, ch.ID)
	if err != nil {
		return link.Traits{}, err
	}
	return sheet.Traits, nil
}
