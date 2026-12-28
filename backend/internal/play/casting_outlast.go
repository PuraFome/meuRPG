package play

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/platform/uid"
	"github.com/PuraFome/meuRPG/backend/internal/play/lingering"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// A concentration outlives its combat (SRD 5.1, "Duration"): each character, NPCs included, that still concentrates on a
// spell when the combat ends has a live cast in spell_casts, with the id of the cast (the group of what it left on the
// characters), the time it has left and the players who read the caster there (read_by). The areas stay with the combat.

// concentrationHolders are the effects and areas the concentrations of the combat hold, read before the combat gives
// the effects back to the characters.
func (s *Service) concentrationHolders(ctx context.Context, c *combatTx) ([]lingering.Holder, error) {
	rows, err := c.q.ListLastingEffects(ctx, c.enc.ID)
	if err != nil {
		return nil, fmt.Errorf("list the effects: %w", err)
	}
	var out []lingering.Holder
	for _, st := range rows {
		if st.Concentration {
			out = append(out, lingering.Holder{Caster: conv.OrZero(st.SourceID), CastID: conv.OrZero(st.GroupID), SpellKey: conv.OrZero(st.SourceKey), On: st.CombatantID, EndsRound: st.EndsRound})
		}
	}
	zones, err := listZones(ctx, c)
	if err != nil {
		return nil, err
	}
	for _, z := range zones {
		if z.row.Concentration {
			out = append(out, lingering.Holder{Caster: z.row.OwnerID, CastID: z.row.CastID, SpellKey: z.row.SpellKey, EndsRound: z.row.EndsRound})
		}
	}
	return out, nil
}

// combatConcentrationCasts are the latest concentration cast of each combatant and spell in the combat's events (the key
// is the combatant's ID and the spell's), the undone ones left out. With no spell, the entry is the round a combatant
// came into the running fight.
func combatConcentrationCasts(ctx context.Context, c *combatTx) (map[[2]string]lingering.Cast, error) {
	events, err := c.q.ListEncounterEvents(ctx, playdb.ListEncounterEventsParams{EncounterID: &c.enc.ID, Limit: logEventLimit})
	if err != nil {
		return nil, fmt.Errorf("list the combat's events: %w", err)
	}
	out, undone := map[[2]string]lingering.Cast{}, map[string]bool{}
	for _, e := range events { // newest first
		if e.Kind == eventActionUndone {
			markUndone(undone, e.Payload)
		}
		if undone[e.ID] || (e.Kind != eventSpellCast && e.Kind != eventCreatureSummoned && e.Kind != eventCombatantsAdded) {
			continue
		}
		ev, err := readEvent(e.Payload)
		if err != nil {
			return nil, err
		}
		noteConcentration(out, e.Kind, ev)
	}
	return out, nil
}

// noteConcentration keeps in out what an event of the kind says, the events read newest first.
func noteConcentration(out map[[2]string]lingering.Cast, kind string, ev actionEvent) {
	key := [2]string{ev.Actor, ev.Key}
	switch {
	case kind == eventCombatantsAdded:
		if ev.Joined {
			out[key] = lingering.Cast{Round: ev.Round}
		}
		if in := ev.Arrived; in != nil {
			for _, id := range in.IDs {
				out[[2]string{id, ""}] = lingering.Cast{Round: in.Round}
			}
		}
	case kind != eventSpellCast || ev.Concentrate:
		if _, known := out[key]; !known {
			out[key] = concentrationCastOf(ev)
		}
	}
}

// concentrationCastOf is the cast an event tells of.
func concentrationCastOf(ev actionEvent) lingering.Cast {
	cast := lingering.Cast{Found: true, ID: ev.CastID, Round: ev.Round}
	if ev.Slot != nil {
		cast.SlotLevel, cast.SlotPact = ev.Slot.Level, ev.Slot.Pact
	}
	return cast
}

// keptCopy is the concentration one combatant holds as its combat ends.
type keptCopy struct {
	lingering.Copy
	cb   playdb.Combatant
	held playdb.SpellCast // the character's running concentration cast; zero with none
	cast lingering.Cast
	det  *rules.SpellDetails
}

// keepConcentrations runs when a combat ends, after endCarriedCasts. Who keeps no effects (keepersOf) keeps no cast:
// one a copy of an NPC carried into the fight ends here.
func (s *Service) keepConcentrations(ctx context.Context, c *combatTx, cs []playdb.Combatant, holders []lingering.Holder) error {
	chars, err := s.combatCharacters(ctx, c, cs)
	if err != nil {
		return err
	}
	keeps, err := s.keepersOf(ctx, c, cs, nil)
	if err != nil {
		return err
	}
	casts, err := combatConcentrationCasts(ctx, c)
	if err != nil {
		return err
	}
	for _, cb := range cs {
		if _, keeper := combatantByID(keeps, cb.ID); !keeper {
			if err := s.endCopysCast(ctx, c, cb); err != nil {
				return err
			}
			continue
		}
		if err := s.keepCast(ctx, c, cs, chars, holders, casts, cb); err != nil {
			return err
		}
	}
	return s.endUnheldConcentrations(ctx, c) // what no kept cast holds ends with the fight
}

// endCopysCast ends the concentration cast of the NPC behind a combatant that keeps none.
func (s *Service) endCopysCast(ctx context.Context, c *combatTx, cb playdb.Combatant) error {
	if cb.Kind != kindNPC || !backedByCharacter(cb) {
		return nil
	}
	live, err := c.q.ListLiveSpellCastsOfCaster(ctx, cb.CharacterID)
	if err != nil {
		return fmt.Errorf("list the caster's casts: %w", err)
	}
	if i := slices.IndexFunc(live, func(r playdb.SpellCast) bool { return r.Concentrating }); i >= 0 {
		return s.closeConcentrating(ctx, c, live[i])
	}
	return nil
}

// combatCharacters are the characters behind the combatants, by ID.
func (s *Service) combatCharacters(ctx context.Context, c *combatTx, cs []playdb.Combatant) (map[string]link.Character, error) {
	var ids []string
	for _, cb := range cs {
		if backedByCharacter(cb) {
			ids = append(ids, cb.CharacterID)
		}
	}
	chars, err := s.roster.SessionCharacters(ctx, c.tx, c.session.CampaignID, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]link.Character, len(chars))
	for _, ch := range chars {
		out[ch.ID] = ch
	}
	return out, nil
}

// keptCopyOf is what cb concentrates on and the time it has left; false for a spell the catalog no longer knows.
func (s *Service) keptCopyOf(ctx context.Context, c *combatTx, cb playdb.Combatant, holders []lingering.Holder, cast lingering.Cast, since int32) (keptCopy, bool, error) {
	k := keptCopy{cb: cb, cast: cast}
	content, err := s.contentOf(ctx, c)
	if err != nil {
		return k, false, err
	}
	det, known := content.SpellDetails(*cb.ConcentrationSpell)
	if !known {
		return k, false, nil
	}
	live, err := c.q.ListLiveSpellCastsOfCaster(ctx, cb.CharacterID)
	if err != nil {
		return k, false, fmt.Errorf("list the caster's casts: %w", err)
	}
	if i := slices.IndexFunc(live, func(r playdb.SpellCast) bool { return r.Concentrating }); i >= 0 {
		k.held = live[i]
	}
	spellSeconds, _ := det.Duration.Seconds()
	running := lingering.Running{ID: k.held.ID, SpellKey: k.held.SpellKey, Seconds: conv.OrZero(k.held.DurationSeconds), Since: since}
	k.det, k.Copy = det, lingering.CopyOf(holders, cb.ID, *cb.ConcentrationSpell, running, cast, c.enc.Round, spellSeconds)
	return k, true, nil
}

// keepCast keeps what cb concentrates on: the carried cast with the time it has left, or the row of a new one.
func (s *Service) keepCast(ctx context.Context, c *combatTx, cs []playdb.Combatant, chars map[string]link.Character, holders []lingering.Holder, casts map[[2]string]lingering.Cast, cb playdb.Combatant) error {
	key := conv.OrZero(cb.ConcentrationSpell)
	if key == "" || key == concentrationReadied || cb.Defeated {
		return nil
	}
	k, known, err := s.keptCopyOf(ctx, c, cb, holders, casts[[2]string{cb.ID, key}], casts[[2]string{cb.ID, ""}].Round)
	if err != nil || !known {
		return err
	}
	if k.Carried {
		return s.shortenCarried(ctx, c, k.held, k.Time)
	}
	return s.insertKeptCast(ctx, c, cs, chars, k)
}

// holdTogether puts what the caster's concentration on the spell left on the characters under the cast that keeps it,
// so that they end together.
func holdTogether(ctx context.Context, c *combatTx, castID, casterID, spellKey string) error {
	if err := c.q.GroupConcentrationEffects(ctx, playdb.GroupConcentrationEffectsParams{
		GroupID: castID, CampaignID: c.session.CampaignID, CasterID: casterID, SourceKey: spellKey,
	}); err != nil {
		return fmt.Errorf("group the effects of a concentration: %w", err)
	}
	return nil
}

// shortenCarried gives a cast carried through the combat the time it has left, or ends it with none.
func (s *Service) shortenCarried(ctx context.Context, c *combatTx, held playdb.SpellCast, left lingering.Time) error {
	switch {
	case held.Status != castActive:
		return nil
	case left.Over:
		_, _, _, err := s.closeCast(ctx, c, held, castEnded, endConcentration)
		return err
	}
	if err := holdTogether(ctx, c, held.ID, held.CasterID, held.SpellKey); err != nil || left.Seconds == nil {
		return err
	}
	if err := c.q.SetSpellCastDuration(ctx, playdb.SetSpellCastDurationParams{ID: held.ID, DurationSeconds: left.Seconds}); err != nil {
		return fmt.Errorf("set the time the cast has left: %w", err)
	}
	return nil
}

// insertKeptCast writes the row of a cast made in the combat; with no time left there is none, and all it held goes.
// The character's cast from before closes.
func (s *Service) insertKeptCast(ctx context.Context, c *combatTx, cs []playdb.Combatant, chars map[string]link.Character, k keptCopy) error {
	id, err := freeCastID(ctx, c, k.ID)
	if err != nil {
		return err
	}
	// First, so that closing the old cast takes nothing the new one holds.
	if err := holdTogether(ctx, c, id, k.cb.CharacterID, *k.cb.ConcentrationSpell); err != nil {
		return err
	}
	if held := k.held; held.ID != "" {
		held.Concentrating = false // the creatures it would dismiss are the new cast's
		if _, _, _, err := s.closeCast(ctx, c, held, castEnded, endConcentration); err != nil {
			return err
		}
	}
	if k.Time.Over {
		if err := s.endKeptEffects(ctx, c, id); err != nil {
			return err
		}
		_, err := s.dismissConcentrationCreatures(ctx, c, k.cb.CharacterID)
		return err
	}
	players, err := s.campaigns.PlayerIDs(ctx, c.tx, c.session.CampaignID)
	if err != nil {
		return err
	}
	readBy := c.readersOf(players, cs, k.cb)
	if own := chars[k.cb.CharacterID].PlayerUserID; own != "" && !k.cb.Hidden { // the caster's player always reads it
		readBy = lingering.Union(readBy, []string{own})
	}
	targets, err := c.keptTargets(players, cs, chars, k.Held)
	if err != nil {
		return err
	}
	var restEnds *string
	if rest := rules.EndedByRest(k.det.Duration); rest != "" {
		restEnds = &rest
	}
	row, err := c.q.InsertCombatSpellCast(ctx, playdb.InsertCombatSpellCastParams{
		ID: id, CampaignID: c.session.CampaignID, GameSessionID: c.session.ID, CasterID: k.cb.CharacterID, SpellKey: *k.cb.ConcentrationSpell,
		SlotLevel: k.cast.SlotLevel, SlotPact: k.cast.SlotPact, DurationSeconds: k.Time.Seconds, RestEnds: restEnds,
		Secret: k.cb.Hidden, ReadBy: readBy, Targets: targets, StartedAt: c.now,
	})
	if err != nil {
		return fmt.Errorf("keep the concentration: %w", err)
	}
	c.castsTold(row)
	return nil
}

// endKeptEffects ends what the cast left on the characters.
func (s *Service) endKeptEffects(ctx context.Context, c *combatTx, id string) error {
	id, ok := uid.Canonical(id)
	if !ok {
		return nil
	}
	return s.endCharacterEffectsOfCast(ctx, c, id)
}

// freeCastID is the id the new row takes: the cast's, or a fresh one when it has none or another row has it.
func freeCastID(ctx context.Context, c *combatTx, id string) (string, error) {
	if id, ok := uid.Canonical(id); ok {
		_, err := c.q.GetSpellCast(ctx, playdb.GetSpellCastParams{ID: id, CampaignID: c.session.CampaignID})
		if errors.Is(err, pgx.ErrNoRows) {
			return id, nil
		}
		if err != nil {
			return "", fmt.Errorf("find a cast with the id: %w", err)
		}
	}
	return uuid.NewString(), nil
}

// readersOf are the players who read the combatant as the combat ends, never nil: none for a Hidden one, and on a map with
// the fog of war only those who see it.
func (c *combatTx) readersOf(players []string, cs []playdb.Combatant, cb playdb.Combatant) []string {
	out := []string{}
	for _, u := range players {
		if !cb.Hidden && (c.sight == nil || !c.sight.unseenFor(u, cs)[cb.ID]) {
			out = append(out, u)
		}
	}
	return out
}

// keptTargets are the characters that hold the cast's effects and that the combat kept from no player, never a combat-only one.
func (c *combatTx) keptTargets(players []string, cs []playdb.Combatant, chars map[string]link.Character, mine []lingering.Holder) ([]byte, error) {
	out := []castTarget{}
	for _, h := range mine {
		on, ok := combatantByID(cs, h.On)
		if !ok || !backedByCharacter(on) || chars[on.CharacterID].CombatOnly || on.Hidden || !h.Running(c.enc.Round) ||
			slices.ContainsFunc(out, func(t castTarget) bool { return t.ID == on.CharacterID }) {
			continue
		}
		if len(c.readersOf(players, cs, on)) == len(players) {
			out = append(out, castTarget{ID: on.CharacterID})
		}
	}
	return json.Marshal(out)
}
