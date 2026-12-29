package play

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/vitalsdiff"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// Where the casts outside a combat meet a combat, and a rest (SRD 5.1, "Spellcasting",
// "Resting").
//
//   - A casting that takes time and is still going when its caster joins a combat goes
//     on: the caster spends the action of each turn on it (SRD 5.1, "Longer Casting
//     Times"), and the table decides when it completes.
//   - The concentration the caster holds, a casting's too, goes into the combat: the
//     combatant concentrates on the spell, and gives it back when the combat ends (or the
//     spell ends there).
//   - Mage Armor on the character goes to its combatant, which the combat reads.
//   - A rest ends the spells whose whole duration it covers.

// carryCasts runs when a character joins a combat (addParticipants): it fails the
// casting that was going, carries the concentration into the combatant and puts Mage
// Armor on it. Nothing happens for a character with no cast.
func (s *Service) carryCasts(ctx context.Context, c *combatTx, cb playdb.Combatant) error {
	live, err := c.q.ListLiveSpellCastsOfCaster(ctx, cb.CharacterID)
	if err != nil {
		return fmt.Errorf("list the caster's casts: %w", err)
	}
	for _, r := range live {
		// A cast that takes time goes on in the combat: the caster spends the action of each
		// of its turns on it and keeps concentrating (SRD 5.1, "Longer Casting Times"). Both a
		// casting and a concentration spell are carried by the combatant, which gives them
		// back when the combat ends.
		if r.Concentrating && r.CarriedEncounterID == nil {
			spell := r.SpellKey
			if err := c.q.SetCombatantConcentration(ctx, playdb.SetCombatantConcentrationParams{ID: cb.ID, ConcentrationSpell: &spell}); err != nil {
				return fmt.Errorf("carry the concentration into the combat: %w", err)
			}
			if err := c.q.SetSpellCastConcentration(ctx, playdb.SetSpellCastConcentrationParams{ID: r.ID, Concentrating: true, CarriedEncounterID: &c.enc.ID}); err != nil {
				return fmt.Errorf("mark the concentration as carried: %w", err)
			}
			c.castsTold(r)
		}
	}
	return nil
}

// endCarriedCasts runs when a combat ends (endEncounter), or for only those who leave a running one: the concentration its
// combatants held goes back to the casts. A spell whose concentration ended in the
// fight (broken, or replaced by another) ends with it; a casting whose concentration
// broke fails, and no slot was spent (SRD 5.1, "Longer Casting Times").
func (s *Service) endCarriedCasts(ctx context.Context, c *combatTx, cs, only []playdb.Combatant) error {
	carried, err := c.q.ListCarriedSpellCasts(ctx, &c.enc.ID)
	if err != nil {
		return fmt.Errorf("list the carried casts: %w", err)
	}
	for _, r := range carried {
		if !amongLeavers(only, func(o playdb.Combatant) bool { return o.CharacterID == r.CasterID }) {
			continue // it fights on
		}
		mine := func(o playdb.Combatant) bool { return o.CharacterID == r.CasterID && !isCreature(o) }
		i := slices.IndexFunc(cs, mine) // copies of an NPC share the character: any of them may hold the spell
		if i >= 0 && !slices.ContainsFunc(cs, func(o playdb.Combatant) bool { return mine(o) && holdsConcentration(o, r.SpellKey) }) {
			holds := slices.ContainsFunc(cs, func(o playdb.Combatant) bool { return mine(o) && o.ConcentrationSpell != nil })
			if err := s.closeLostCast(ctx, c, r, holds); err != nil {
				return err
			}
		} else if err := c.q.SetSpellCastConcentration(ctx, playdb.SetSpellCastConcentrationParams{ID: r.ID, Concentrating: true}); err != nil {
			return fmt.Errorf("give the concentration back: %w", err)
		} else {
			c.castsTold(r)
		}
	}
	return nil
}

// amongLeavers says a give-back is for the combatant that match picks: for all of them when the fight ends (only nil).
func amongLeavers(only []playdb.Combatant, match func(playdb.Combatant) bool) bool {
	return only == nil || slices.ContainsFunc(only, match)
}

// closeLostCast ends a carried cast whose concentration no combatant of its caster kept; holds says one of them holds
// another spell.
func (s *Service) closeLostCast(ctx context.Context, c *combatTx, r playdb.SpellCast, holds bool) error {
	if holds {
		r.Concentrating = false // it holds another spell: the creatures are that one's
	}
	return s.closeConcentrating(ctx, c, r)
}

// holdsConcentration says the combatant concentrates on the spell.
func holdsConcentration(cb playdb.Combatant, spellKey string) bool {
	return cb.ConcentrationSpell != nil && *cb.ConcentrationSpell == spellKey
}

// endSpellsAtRest ends the spells a rest of restMinutes covers (a short rest is at least
// 60, a long rest at least 480): the ones that last, whose whole duration is no longer
// than the rest (SRD 5.1, "Resting"). The campaign's rest calls it, inside its own
// transaction. It returns the casts it ended and the vitals it changed.
func (s *Service) endSpellsAtRest(ctx context.Context, c *combatTx, restMinutes int) (ended []string, vitals []*playv1.CharacterVitals, err error) {
	live, err := c.q.ListLiveSpellCasts(ctx, c.session.CampaignID)
	if err != nil {
		return nil, nil, fmt.Errorf("list the casts: %w", err)
	}
	for _, r := range live {
		if r.Status != castActive || r.DurationSeconds == nil || int(*r.DurationSeconds) > restMinutes*secondsPerMinute {
			continue
		}
		if err := s.endCarried(ctx, c, r); err != nil {
			return nil, nil, err
		}
		_, v, _, err := s.closeCast(ctx, c, r, castEnded, endRest)
		if err != nil {
			return nil, nil, err
		}
		ended, vitals = append(ended, r.ID), append(vitals, v...)
	}
	return ended, vitals, nil
}

const secondsPerMinute = 60

// advanceConcentrations takes game time that passed off the time each running concentration has left, and ends the ones
// with none (SRD 5.1, "Duration"). A spell with no time keeps none. A combat that is fighting counts its casts in rounds;
// one still in setup does not, so the casts it carries lose the time too.
func (s *Service) advanceConcentrations(ctx context.Context, c *combatTx, seconds int32) error {
	setup, err := setupEncounter(ctx, c.q, c.session.ID)
	if err != nil {
		return err
	}
	live, err := c.q.ListLiveSpellCasts(ctx, c.session.CampaignID)
	if err != nil {
		return fmt.Errorf("list the casts: %w", err)
	}
	for _, r := range live {
		counted := r.CarriedEncounterID != nil && (setup == nil || setup.ID != *r.CarriedEncounterID)
		if r.Status != castActive || !r.Concentrating || r.DurationSeconds == nil || counted {
			continue
		}
		if err := s.passCastTime(ctx, c, r, seconds); err != nil {
			return err
		}
	}
	return nil
}

// passCastTime takes the seconds off one running concentration, or ends it when they cover what it has left.
func (s *Service) passCastTime(ctx context.Context, c *combatTx, r playdb.SpellCast, seconds int32) error {
	if left := *r.DurationSeconds - seconds; left > 0 {
		if err := c.q.SetSpellCastDuration(ctx, playdb.SetSpellCastDurationParams{ID: r.ID, DurationSeconds: &left}); err != nil {
			return fmt.Errorf("set the time the cast has left: %w", err)
		}
		c.castsTold(r)
		return s.shortenSetupRows(ctx, c, r, roundsOfSeconds(*r.DurationSeconds)-roundsOfSeconds(left))
	}
	if err := s.endCarried(ctx, c, r); err != nil {
		return err
	}
	_, vitals, _, err := s.closeCast(ctx, c, r, castEnded, endConcentration)
	c.told = append(c.told, vitals...)
	return err
}

// setupEncounter is the session's open combat while it is still in setup, nil otherwise.
func setupEncounter(ctx context.Context, q *playdb.Queries, sessionID string) (*playdb.Encounter, error) {
	enc, err := q.GetOpenEncounter(ctx, sessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find the open encounter: %w", err)
	}
	if enc.Status != statusSetup {
		return nil, nil
	}
	return &enc, nil
}

// changeCarried runs change on what the combat in setup that carries the cast holds of it, through the combatant that
// concentrates on it. A cast no combat carries asks nothing of the database. A combat in setup has no windows, turns or
// replays to settle: openTx with the same hints is enough (settlingTx is for the writes of SettlingSight), and so is telling
// what changed (tellChange). The hint of the combat is for the players who read what the change touched (changedReaders).
func (s *Service) changeCarried(ctx context.Context, c *combatTx, r playdb.SpellCast, change func(sub *combatTx, holder playdb.Combatant) error) error {
	sub, cs, i, err := s.setupHolder(ctx, c, r)
	if err != nil || i < 0 {
		return err
	}
	read, is, err := s.diffReaders(ctx, sub, "", func() error { return change(sub, cs[i]) })
	if err != nil {
		return err
	}
	read.see(cs[i].ID) // its concentration is read on it
	if err := touch(ctx, sub); err != nil {
		return err
	}
	if err := flushZoneLines(ctx, sub); err != nil {
		return err
	}
	if err := s.keepSetupTold(ctx, c, sub.enc, is.cs, read); err != nil {
		return err
	}
	if sub.hints != nil {
		s.tellChange(sub.hints, c.session.CampaignID, sub)
		s.tellSetup(sub.hints, c.session.CampaignID, sub.enc, read)
	}
	return nil
}

// keepSetupTold notes, for the keyed event, that the combat in setup changed and who of r is told, as the players see the
// combat now: its retry tells them.
func (s *Service) keepSetupTold(ctx context.Context, c *combatTx, enc playdb.Encounter, cs []playdb.Combatant, r endReaders) error {
	var f *fogSight
	if s.fog != nil && enc.MapID != nil {
		sight, err := s.fog.CombatSight(ctx, c.tx, c.session.CampaignID, *enc.MapID)
		if err != nil {
			return fmt.Errorf("read what the players see: %w", err)
		}
		if sight != nil {
			f = &fogSight{sight: sight}
		}
	}
	all, users := r.users(cs, f)
	c.setupChanged, c.setupAll, c.setupUsers = true, c.setupAll || all, append(c.setupUsers, users...)
	return nil
}

// setupHolder is the combat in setup that carries the cast, its combatants and which of them concentrates on it: -1 when
// there is none.
func (s *Service) setupHolder(ctx context.Context, c *combatTx, r playdb.SpellCast) (*combatTx, []playdb.Combatant, int, error) {
	if r.CarriedEncounterID == nil || !r.Concentrating || c.session.ID == "" {
		return nil, nil, -1, nil
	}
	enc, err := setupEncounter(ctx, c.q, c.session.ID)
	if err != nil || enc == nil || enc.ID != *r.CarriedEncounterID {
		return nil, nil, -1, err
	}
	sub, err := s.openTx(ctx, combatTx{tx: c.tx, q: c.q, session: c.session, enc: *enc, now: c.now, actorUserID: c.actorUserID, svc: s, master: true, hints: c.news()})
	if err != nil {
		return nil, nil, -1, err
	}
	cs, err := listCombatants(ctx, sub)
	return sub, cs, slices.IndexFunc(cs, func(o playdb.Combatant) bool {
		return o.CharacterID == r.CasterID && !isCreature(o) && holdsConcentration(o, r.SpellKey)
	}), err
}

// freeCarried stops the holder concentrating: what a cast that ended otherwise than by its time leaves in the combat.
func (s *Service) freeCarried(ctx context.Context, c *combatTx, r playdb.SpellCast) error {
	return s.changeCarried(ctx, c, r, func(sub *combatTx, holder playdb.Combatant) error {
		if err := sub.q.SetCombatantConcentration(ctx, playdb.SetCombatantConcentrationParams{ID: holder.ID}); err != nil {
			return fmt.Errorf("end the concentration of the combatant: %w", err)
		}
		return nil
	})
}

// endCarried ends, for a cast whose time ran out, the concentration of the holder as the combat ends one: its effects,
// areas and creatures go with it. closeCast cannot call it: stopConcentrating leads back to closeCast.
func (s *Service) endCarried(ctx context.Context, c *combatTx, r playdb.SpellCast) error {
	return s.changeCarried(ctx, c, r, func(sub *combatTx, holder playdb.Combatant) error {
		ev := actionEvent{Round: sub.enc.Round, Actor: holder.ID}
		if err := s.stopConcentrating(ctx, sub, holder, &ev); err != nil {
			return err
		}
		if len(ev.Dismissed) > 0 {
			c.creaturesLeft = append(c.creaturesLeft, r.CasterID)
		}
		return nil
	})
}

// shortenSetupRows takes the whole rounds the cast lost off what the holder's concentration keeps in the combat, which is
// where its end reads the time left from. An effect that is not a concentration's keeps its rounds.
func (s *Service) shortenSetupRows(ctx context.Context, c *combatTx, r playdb.SpellCast, lost int32) error {
	if lost <= 0 {
		return nil
	}
	return s.changeCarried(ctx, c, r, func(sub *combatTx, holder playdb.Combatant) error {
		rows, err := sub.q.ListLastingEffects(ctx, sub.enc.ID)
		if err != nil {
			return fmt.Errorf("list the effects in the combat: %w", err)
		}
		for _, st := range rows {
			if !st.Concentration || conv.OrZero(st.SourceID) != holder.ID || st.EndsRound == nil {
				continue
			}
			round := max(*st.EndsRound-lost, st.StartedRound)
			if _, err := sub.q.SetLastingEffectEnds(ctx, playdb.SetLastingEffectEndsParams{ID: st.ID, DurationKind: st.DurationKind, EndsRound: &round, EndsCombatantID: st.EndsCombatantID, EndsPhase: st.EndsPhase}); err != nil {
				return fmt.Errorf("take the time off the effect: %w", err)
			}
		}
		return nil
	})
}

// armorWithSpells is the armor class a character has with the effects that last on it (Mage
// Armor, SRD 5.1): the better of the sheet's and the effect's base, never under the effects' floor
// (Barkskin). A combat reads them from the combatant instead; this is for what hits a character outside one (a trap).
func (s *Service) armorWithSpells(ctx context.Context, q *playdb.Queries, _, characterID string, sheetAC int) (int, error) {
	base, floor, err := s.effectArmorOf(ctx, q, characterID)
	if err != nil {
		return sheetAC, err
	}
	return combat.FinalArmorClass(int(floor), max(sheetAC, int(base))), nil
}

// concentrationCheck is what hit points taken ask of a spell cast outside a combat that
// the character concentrates on: the cast and the Constitution saving throw DC to keep it
// (0: no save, the concentration is over).
type concentrationCheck struct {
	castID string
	dc     int32
}

// concentrationAfter looks at a correction of a character's hit points, or a trap's damage, made
// outside the combat's own rolls: damage (vitalsdiff.DamageTaken) asks for a Constitution saving throw, DC 10 or half the
// damage, whichever is higher, and 0 hit points end the concentration (the character is
// incapacitated, SRD 5.1, "Duration"). The app only reminds: the table rolls, and the master
// ends the spell when the save fails (EndActiveSpell). A character in a combat has the
// combat's own concentration, which the combat asks for.
func (s *Service) concentrationAfter(ctx context.Context, tx pgx.Tx, q *playdb.Queries, session playdb.GameSession, h *hints, m authz.Membership, before, after *playv1.CharacterVitals) (concentrationCheck, error) {
	var out concentrationCheck
	taken := vitalsdiff.DamageTaken(before, after)
	if taken <= 0 {
		return out, nil
	}
	r, found, err := concentratedCast(ctx, q, after.GetCharacterId())
	if err != nil || !found {
		return out, err
	}
	out.castID = r.ID
	if after.GetHitPointsCurrent() > 0 {
		out.dc = vitalsdiff.SaveDC(taken)
		return out, nil
	}
	c, err := s.openTx(ctx, combatTx{tx: tx, q: q, session: session, now: s.now(), actorUserID: m.UserID, svc: s, master: true, castHints: h})
	if err != nil {
		return out, err
	}
	return out, s.closeConcentrating(ctx, c, r)
}

// roundsOfSeconds is the game time in rounds an effect enters a combat with: a partial round
// does not count as a full one, so 59 seconds are 9 rounds.
func roundsOfSeconds(seconds int32) int32 { return seconds / rules.SecondsPerRound }
