package play

import (
	"context"
	"fmt"
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/reaction"
)

// A quiet save is the failed save of a creature with Legendary Resistance and a use left that the caster's player does
// not see at the cast. Nothing of the cast lands on it and one window of the master's opens for the cast, which holds
// nothing: the combat goes on. The window keeps the spell as it was cast and the saves as they were rolled, and the
// master's answer lands them: no d20 is rolled again.

// quietLanding is what a quiet window keeps to land its saves: ids and numbers only.
type quietLanding struct {
	CastID string `json:"cast_id"`
	// Col and Row are the caster's square at the cast, which a forced move pushes away from.
	Col *int32 `json:"col,omitempty"`
	Row *int32 `json:"row,omitempty"`
	// Spell is the spell as it was cast, without its name.
	Spell   link.Spell `json:"spell"`
	Level   int        `json:"level"`
	Ability string     `json:"ability,omitempty"`
	// Hits are the targets that wait, with their saves as rolled, and CoverUsers the players their cover is counted over.
	Hits       []castHit `json:"hits"`
	CoverUsers []string  `json:"cover_users,omitempty"`
	// Reveal says the table's rule reveals a hidden creature the area hit, when the window is answered.
	Reveal bool `json:"reveal,omitempty"`
	// Lost says the caster stopped concentrating on this cast.
	Lost bool `json:"lost,omitempty"`
}

// landedTargets are the targets the cast has a hit for.
func (f *castFlow) landedTargets() []playdb.Combatant {
	return slices.DeleteFunc(slices.Clone(f.targs), func(t playdb.Combatant) bool {
		return slices.ContainsFunc(f.quietHits, func(h castHit) bool { return h.Target == t.ID })
	})
}

// quietHidden are the hidden creatures whose save waits.
func (f *castFlow) quietHidden() []string {
	var out []string
	for _, h := range f.quietHits {
		if h.HiddenAtCast {
			out = append(out, h.Target)
		}
	}
	return out
}

// openQuiet opens the master's window for the saves of the cast that wait quietly.
func (f *castFlow) openQuiet(ctx context.Context) error {
	if len(f.quietHits) == 0 {
		return nil
	}
	reveal, _ := revealDecision(f.c.rules.HiddenAreaHits, f.req.RevealHidden) // a player's request carries no choice
	kept := actionEvent{Hits: slices.Clone(f.quietHits)}
	packCoverSeen(&kept)
	land := &quietLanding{
		CastID: f.out.made.CastID, Col: f.caster.GridCol, Row: f.caster.GridRow,
		Spell: f.sp, Level: f.slotLevel, Ability: f.abilityKey, Hits: kept.Hits, CoverUsers: kept.CoverUsers, Reveal: reveal,
	}
	land.Spell.Name = ""
	trigger := windowTrigger{Actor: f.caster.ID, Key: f.call.spellKey, Spell: f.call.spellKey, Level: clamp32(f.slotLevel, 0, 9), Roll: "cast", Quiet: true, Landing: land}
	for _, h := range f.quietHits {
		trigger.Held = append(trigger.Held, h.Target)
		trigger.Resist = append(trigger.Resist, resistOffer{Who: h.Target, D20: h.Save.D20, Total: h.Save.Total, DC: h.Save.DC, countedRoll: h.Save.countedRoll})
	}
	_, err := f.s.openWindows(ctx, f.c, newGroup(), nil, []windowSpec{{kind: reaction.LegendaryResistance, trigger: trigger}})
	return err
}

// landQuietSaves lands the saves of an answered quiet window on the creatures still in the combat, the chosen ones as
// successes, and writes what it did into the answer's event.
func (s *Service) landQuietSaves(ctx context.Context, c *combatTx, m authz.Membership, t windowTrigger, chosen []string, got *answered) error {
	land := t.Landing
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	caster, ok := combatantByID(cs, t.Actor)
	if !ok {
		return errNotYourTurnToAnswer()
	}
	if land.Col != nil {
		caster.GridCol, caster.GridRow = land.Col, land.Row
	}
	terrain, err := s.terrainOf(ctx, c.tx, m.CampaignID, c.enc)
	if err != nil {
		return err
	}
	f := &castFlow{
		s: s, c: c, m: m, req: &playv1.CastSpellRequest{}, call: castCall{spellKey: t.Key}, out: &castOut{},
		v: c.viewer(m, cs), cs: cs, caster: caster, sp: land.Spell, slotLevel: land.Level, abilityKey: land.Ability, terrain: terrain,
	}
	c.castID = land.CastID
	f.out.made = actionEvent{Round: c.enc.Round, Secret: true, Actor: t.Actor, Key: t.Key, CastID: land.CastID, CoverUsers: land.CoverUsers}
	if err := f.landQuiet(ctx, land, chosen); err != nil {
		return err
	}
	revealed, err := f.revealLanded(ctx, m, land.Reveal)
	if err != nil {
		return err
	}
	got.ev, got.kind = f.out.made, eventLegendarySaveAnswered
	c.pushed = append(c.pushed, pushesOf(got.ev.Hits)...)
	got.publish = s.quietPublisher(m.CampaignID, got.ev, revealed)
	return nil
}

// landQuiet is what the cast does to the creatures that waited: their damage, forced move and lasting effect.
func (f *castFlow) landQuiet(ctx context.Context, land *quietLanding, chosen []string) error {
	modes, err := f.s.spellModes(ctx, f.c, f.m, f.v, f.cs, f.caster, f.req, "")
	if err != nil {
		return err
	}
	for _, hit := range land.Hits {
		target, ok := combatantByID(f.cs, hit.Target)
		if !ok {
			continue // it left the combat: nothing lands on it
		}
		if err := f.landQuietHit(ctx, target, hit, slices.Contains(chosen, target.ID), modes); err != nil {
			return err
		}
	}
	if len(f.out.made.Hits) == 0 {
		return nil
	}
	if err := f.pushFailedSaves(ctx); err != nil {
		return err
	}
	if f.sp.Concentration && land.Lost {
		return nil
	}
	return f.s.applyLastingSpell(ctx, f.c, f.cs, f.sp, f.slotLevel, f.caster, f.targs, f.abilityKey, &f.out.made)
}

// landQuietHit is one creature's kept save: Legendary Resistance when the master chose it, and the damage it leaves.
func (f *castFlow) landQuietHit(ctx context.Context, target playdb.Combatant, hit castHit, resist bool, modes *spellModes) error {
	save := *hit.Save
	hit.Save = &save
	if resist {
		resisted, left, err := f.s.spendResistance(ctx, f.c, target)
		if err != nil {
			return err
		}
		if resisted {
			save.Saved, save.Resisted, save.ResistedLeft = true, true, left
		}
	}
	_, creature, _, err := f.s.spellSaveScene(ctx, f.c, f.m.CampaignID, f.sp, target, modes)
	if err != nil {
		return err
	}
	if err := f.s.spellSaveDamage(ctx, f.c, f.sp, f.caster, target, creature, save.Saved, &hit); err != nil {
		return err
	}
	f.targs, f.out.made.Hits = append(f.targs, target), append(f.out.made.Hits, hit)
	return nil
}

// revealLanded reveals the hidden creatures that were hit, when the cast's rule says so, and returns them.
func (f *castFlow) revealLanded(ctx context.Context, m authz.Membership, reveal bool) ([]string, error) {
	var ids []string
	for i, h := range f.out.made.Hits {
		if reveal && h.HiddenAtCast && f.targs[i].Hidden {
			ids = append(ids, h.Target)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	lines, err := f.s.revealCombatants(ctx, f.c, m, ids)
	if err != nil {
		return nil, err
	}
	f.out.made.RevealedHits, f.out.made.RevealLines = true, lines
	return ids, nil
}

// quietPublisher tells the streams of a quiet answer: the master, the players who see a creature it touched, and, when it
// revealed one, the log and the turn.
func (s *Service) quietPublisher(campaignID string, ev actionEvent, revealed []string) func(context.Context, *encounterData) {
	ids := make([]string, len(ev.Hits))
	for i, h := range ev.Hits {
		ids[i] = h.Target
	}
	return func(ctx context.Context, d *encounterData) {
		s.publishEncounterChangedFor(ctx, campaignID, d, ids...)
		s.publishLogChanged(ctx, campaignID, d.enc.ID, len(revealed) > 0)
		s.publishPushed(ctx, campaignID, d, pushesOf(ev.Hits))
		if anyInTurn(d, revealed) {
			s.publishTurnChanged(ctx, campaignID, d)
		}
	}
}

// eachQuiet runs do on every open quiet window.
func eachQuiet(ctx context.Context, c *combatTx, do func(w playdb.ReactionWindow, t windowTrigger) error) error {
	open, err := openWindowsOf(ctx, c)
	if err != nil {
		return err
	}
	for _, w := range open {
		if !windowTriggerOf(w).Quiet {
			continue
		}
		if err := do(w, windowTriggerOf(w)); err != nil {
			return err
		}
	}
	return nil
}

// loseQuietConcentration notes on the caster's quiet windows that it stopped concentrating: what concentration holds of
// their casts does not land any more.
func loseQuietConcentration(ctx context.Context, c *combatTx, casterID string) error {
	return eachQuiet(ctx, c, func(w playdb.ReactionWindow, t windowTrigger) error {
		if t.Actor != casterID {
			return nil
		}
		t.Landing.Lost = true
		if _, err := c.q.SetReactionWindowTrigger(ctx, playdb.SetReactionWindowTriggerParams{ID: w.ID, Trigger: mustJSON(t)}); err != nil {
			return fmt.Errorf("note the lost concentration: %w", err)
		}
		return nil
	})
}

// castQuietBack closes the quiet window of a cast that is undone.
func (u *undoer) castQuietBack(ctx context.Context, _ playdb.Combatant, ev actionEvent) error {
	return eachQuiet(ctx, u.c, func(w playdb.ReactionWindow, t windowTrigger) error {
		if t.Landing.CastID != ev.CastID {
			return nil
		}
		_, err := u.s.closeWindow(ctx, u.c, w, windowClosed, reaction.ReasonTriggerGone, windowOutcome{}, "")
		return err
	})
}
