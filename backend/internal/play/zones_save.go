package play

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/against"
	"github.com/PuraFome/meuRPG/backend/internal/play/apiwords"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/shaping"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/reaction"
)

// The saving throw a zone asks of a player's character, and the damage of a zone with no saving throw. The
// question is the one an effect asks (RollEffectSave, lasting_effects_save.go): an EffectSave reaction window
// whose trigger names the zone. The player rolls in the app or types the d20 as the table's dice say, the app
// adds the bonus, the turn waits for the answer (a quiet question holds nothing), and what the save does (the damage, halved on a pass, or the
// restraint of the web) is done as the zone does it for an NPC. NPCs are rolled by the server at once, as the
// saving throws of a cast are, except one with Legendary Resistance and a use left: the master is asked, as for any
// save the master rolls for a creature, and the answer may name the trait (use_legendary_resistance). The window is
// the master's alone. A player reads the wait any window gives, never what it is for, and no wait for a quiet one.

// zoneWindowGroup is the group of the questions a creature owes on a turn: they are answered in the order
// they were opened, which is the order the spells were cast (the windows of a group are answered one at a time).
func zoneWindowGroup(encounterID, reactorID, mark string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("zone|"+encounterID+"|"+reactorID+"|"+mark)).String()
}

// askZoneSave opens the question of the saving throw: to the creature's player, or, for an NPC with Legendary
// Resistance, to the master (asksTheSave). The question about an NPC the player of the zone's owner does not see at the
// catch, or a hidden one when the owner is an NPC, holds nothing (holds) and keeps what the catch needs to land after the area is gone.
func (s *Service) askZoneSave(ctx context.Context, c *combatTx, cs []playdb.Combatant, k zoneCatch, owner playdb.Combatant) error {
	trigger := windowTrigger{Actor: owner.ID, Target: k.who.ID, Key: k.z.row.SpellKey, Zone: k.z.row.ID, Phase: k.why}
	trigger.ZoneUndo = c.caught != nil || c.kind == eventZoneMoved || c.kind == eventZoneMembersSet
	if k.who.Kind == kindNPC {
		quiet := k.who.Hidden
		if owner.Kind == kindPlayer && owner.UserID != nil {
			var err error
			if quiet, err = c.unseenBy(ctx, *owner.UserID, k.who, cs); err != nil {
				return err
			}
		}
		if quiet {
			trigger.Quiet, trigger.ZoneRow, trigger.Turn, trigger.TurnGroup = true, &k.z.row, k.mark, groupOfMark(cs, k.mark)
		}
	}
	if k.made != nil { // a catch at the cast: the cast records the creature, with the conditions the answer may change
		h := castHit{Target: k.who.ID, waits: trigger.Quiet}
		if trigger.Quiet {
			trigger.Reveal, _ = shaping.RevealDecision(c.rules.HiddenAreaHits, k.made.revealChoice)
		}
		if k.z.def.Kind == zonedef.Prone {
			h.CondSet, h.CondBefore = true, slices.Clone(k.who.Conditions)
		}
		k.made.Hits = append(k.made.Hits, h)
	}
	_, err := s.openWindows(ctx, c, zoneWindowGroup(c.enc.ID, k.who.ID, k.mark), nil, []windowSpec{{kind: reaction.EffectSave, reactor: &k.who, trigger: trigger}})
	return err
}

// catchWithoutSave is a zone whose spell asks no saving throw: the damage waits to be rolled, by whoever rolls the
// caster's damage (the caster's player, or the master for an NPC caster), and lands as every damage does.
func (s *Service) catchWithoutSave(ctx context.Context, c *combatTx, k zoneCatch, owner playdb.Combatant) error {
	f, ok := rules.ParseDice(k.z.row.DamageDice)
	if !ok || f.Count < 1 {
		return nil
	}
	f.Count *= max(k.times, 1)
	return s.openWaitingDamage(ctx, c, waitingDamage{
		from: owner, to: k.who, dice: f, round: k.round,
		line: lastingEvent{Key: k.z.row.SpellKey, Reason: k.why, DType: k.z.row.DamageType, Zone: k.z.row.ID, Mark: k.mark},
	})
}

// zoneSaveStep is what a zone's save answer needs besides the effect save's own: the zone and the turn it
// caught the creature on.
type zoneSaveStep struct {
	z     *zone
	owner playdb.Combatant
}

// loadZoneSave reads the zone a window asks for and starts the event and the log line of the answer.
func (s *Service) loadZoneSave(ctx context.Context, c *combatTx, x *effectSaveStep) error {
	z, ok := x.t.keptZone()
	if !ok {
		row, err := c.q.GetSpellZone(ctx, playdb.GetSpellZoneParams{ID: x.t.Zone, EncounterID: c.enc.ID})
		if z, ok = readZone(row); err != nil || !ok {
			return errNotYourTurnToAnswer() // the window closes with its zone: never reached
		}
	}
	var err error
	if x.cs, err = listCombatants(ctx, c); err != nil {
		return err
	}
	owner, _ := combatantByID(x.cs, z.row.OwnerID)
	x.zone = &zoneSaveStep{z: z, owner: owner}
	x.ability, x.dc = z.row.SaveAbility, z.row.SaveDc
	x.ev = actionEvent{Round: c.enc.Round, Secret: owner.Hidden || x.reactor.Hidden, Actor: owner.ID, Target: x.reactor.ID, Key: z.row.SpellKey}
	x.le = &lastingEvent{Key: z.row.SpellKey, Change: "saved", Targets: []string{x.reactor.ID}, Caster: owner.ID, Reason: x.t.Phase, Ability: x.ability, DC: x.dc}
	// The answer keeps what it does, for the undo of the action that asked.
	if err := shootCaught(ctx, c, x.t.ZoneUndo); err != nil {
		return err
	}
	if c.caught != nil {
		c.caught.answered = x.w.ID
	}
	if x.t.Phase == zoneWhyCast { // CastID rides on every cast-phase zone answer: the undo of the cast gives back the uses the answers spent (zoneResistsBack)
		x.ev.CastID = z.row.CastID
	}
	return nil
}

// revealCaught reveals the creature of a quiet catch at the cast, when the cast's rule says so, with the answer.
func (s *Service) revealCaught(ctx context.Context, c *combatTx, x *effectSaveStep) error {
	if !x.t.Reveal || !x.reactor.Hidden {
		return nil
	}
	lines, err := s.revealCombatants(ctx, c, x.call.m, []string{x.reactor.ID})
	if err != nil {
		return err
	}
	x.ev.Revealed, x.ev.RevealLines, x.ev.Secret = []string{x.reactor.ID}, lines, x.zone.owner.Hidden
	x.reactor.Hidden = false
	return nil
}

// settleZoneSave does what the answered save does to the creature: the damage, halved on a pass, or the restraint.
func (s *Service) settleZoneSave(ctx context.Context, c *combatTx, x *effectSaveStep, saved bool) error {
	if err := s.revealCaught(ctx, c, x); err != nil {
		return err
	}
	if x.call.skip {
		return nil
	}
	k := zoneCatch{z: x.zone.z, who: x.reactor, why: x.t.Phase, round: c.enc.Round}
	if x.t.Quiet { // a late answer of the master: what its landing opens is counted over the zone's owner
		c.lateAnswer, c.roller = true, x.zone.owner.ID
		if lands, err := s.stillLands(ctx, c, k, x.zone.owner, x.t); err != nil || !lands {
			return err
		}
	}
	dealt, err := s.applyZone(ctx, c, x.cs, k, x.zone.owner, saved, &castHit{Target: x.reactor.ID})
	if err != nil {
		return err
	}
	x.le.Amount, x.le.Shown, x.le.DType = dealt.amount, dealt.hit.Shown, dealt.dtype
	if dealt.pending.ID != "" {
		x.ev.Pending = dealt.pending.ID
	}
	if dealt.landed {
		return s.afterDamage(ctx, c, x.reactor, damageLanded{dealer: x.zone.owner.ID, key: k.z.row.SpellKey, pending: dealt.pending, hit: dealt.hit})
	}
	return nil
}

// stillLands says whether a save answered after its catch still does something: the lost action is that of the turn of
// the catch, and a creature the area holds already is not restrained again.
func (s *Service) stillLands(ctx context.Context, c *combatTx, k zoneCatch, owner playdb.Combatant, t windowTrigger) (bool, error) {
	switch k.z.def.Kind {
	case zonedef.Retch:
		sameRound := strings.HasPrefix(t.Turn, turnMark(c.enc.Round, ""))
		return sameRound && slices.Contains(t.TurnGroup, conv.OrZero(c.enc.CurrentCombatantID)), nil
	case zonedef.Restrain:
		held, err := s.heldByZone(ctx, c, k.z, owner, k.who)
		return !held, err
	}
	return true, nil
}

// groupOfMark are the creatures of the turn a mark was written on: the initiative group of the one it names.
func groupOfMark(cs []playdb.Combatant, mark string) []string {
	_, rest, _ := strings.Cut(mark, ":")
	leader, _, _ := strings.Cut(rest, ":")
	for _, run := range groupRuns(cs) {
		if slices.ContainsFunc(run, func(o playdb.Combatant) bool { return o.ID == leader }) {
			return livingIDs(run, "")
		}
	}
	return []string{leader}
}

// keptZone is the zone a quiet window keeps from its catch.
func (t windowTrigger) keptZone() (*zone, bool) {
	if t.ZoneRow == nil {
		return nil, false
	}
	return readZone(*t.ZoneRow)
}

// closeZoneWindows closes the questions a zone had open: it ended. A quiet one stays and lands later, except the one
// that restrains, which the area holds.
func (s *Service) closeZoneWindows(ctx context.Context, c *combatTx, zoneID, reason string) error {
	return s.closeZoneSaves(ctx, c, reason, func(t windowTrigger) bool {
		z, kept := t.keptZone()
		return t.Zone == zoneID && (!kept || z.def.Kind == zonedef.Restrain)
	})
}

// closeZoneSaves closes the open saving throws of effects and zones that the choice takes.
func (s *Service) closeZoneSaves(ctx context.Context, c *combatTx, reason string, takes func(windowTrigger) bool) error {
	open, err := openWindowsOf(ctx, c)
	if err != nil {
		return err
	}
	for _, w := range open {
		if reaction.Kind(w.Kind) != reaction.EffectSave || !takes(windowTriggerOf(w)) {
			continue
		}
		if _, err := s.closeWindow(ctx, c, w, windowClosed, windowReasonOf(reason), windowOutcome{}, ""); err != nil {
			return err
		}
	}
	return nil
}

// closeCastZoneWindows closes the questions the zones of a cast had open, the quiet ones too: the cast is undone.
func (s *Service) closeCastZoneWindows(ctx context.Context, c *combatTx, castID string) error {
	zs, err := listZones(ctx, c)
	if err != nil {
		return err
	}
	return s.closeZoneSaves(ctx, c, endByMaster, func(t windowTrigger) bool {
		return (t.ZoneRow != nil && t.ZoneRow.CastID == castID) ||
			slices.ContainsFunc(zs, func(z *zone) bool { return z.row.CastID == castID && z.row.ID == t.Zone })
	})
}

// zoneResistsBack takes back, newest first, the answers to the questions the action opened (for a cast, to its
// catches), and then, with the action's hit points still as it left them, what its areas did.
func (s *Service) zoneResistsBack(ctx context.Context, c *combatTx, run *undoRun, recent []playdb.ListRecentSessionEventsRow, last playdb.ListRecentSessionEventsRow, ev actionEvent) error {
	at := slices.IndexFunc(recent, func(e playdb.ListRecentSessionEventsRow) bool { return e.ID == last.ID })
	for _, newer := range recent[:max(at, 0)] {
		if newer.Kind != eventLastingSaved {
			continue
		}
		a, err := readEvent(newer.Payload)
		cast := last.Kind == eventSpellCast && ev.CastID != "" && a.CastID == ev.CastID
		asked := ev.ZoneMove != nil && a.ZoneMove != nil && slices.Contains(ev.ZoneMove.Windows, a.ZoneMove.Answered)
		if err != nil || !cast && !asked {
			continue
		}
		if err := s.zoneAnswerBack(ctx, c, run, recent, newer, a); err != nil {
			return err
		}
		run.alsoUndone = append(append(run.alsoUndone, newer.ID), a.linesBefore()...)
	}
	if err := s.checkHolds(ctx, c, ev); err != nil {
		return err
	}
	return s.catchesBack(ctx, c, run, last.Kind, ev)
}

// zoneAnswerBack takes back what one answer to a catch did and spent: what it did to the creature, when it keeps that,
// the creature it revealed, and all the roll of the save paid. The undo's transaction puts the row back; it does not stack
// on a newer grant.
func (s *Service) zoneAnswerBack(ctx context.Context, c *combatTx, run *undoRun, recent []playdb.ListRecentSessionEventsRow, row playdb.ListRecentSessionEventsRow, ev actionEvent) error {
	if err := s.takeBackZoneMoveCompanions(ctx, c, run, recent, row, ev); err != nil { // the concentration first: an area returns only with its own
		return err
	}
	if err := s.catchesBack(ctx, c, run, row.Kind, ev); err != nil {
		return err
	}
	if ev.Turn != nil { // the answer passed the turn: the order goes back with the end that asked it
		if err := (&undoer{s: s, c: c}).totalsBack(ctx, ev.Turn); err != nil {
			return err
		}
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	reactor, here := combatantByID(cs, ev.Target)
	if !here {
		return nil // a creature that left the combat has nothing to put back
	}
	if slices.Contains(ev.Revealed, ev.Target) {
		if err := c.q.SetCombatantHidden(ctx, playdb.SetCombatantHiddenParams{ID: ev.Target, Hidden: true}); err != nil {
			return fmt.Errorf("hide the combatant again: %w", err)
		}
	}
	if err := relabelBack(ctx, c, ev.Relabeled); err != nil {
		return err
	}
	if err := quietAgain(ctx, c, ev.MadeHold); err != nil {
		return err
	}
	u := &undoer{s: s, c: c, cs: cs}
	if err := u.rollPaidBack(ctx, reactor, ev); err != nil {
		return err
	}
	run.vitals = append(run.vitals, u.vitals...)
	return nil
}

// rollPaidBack gives back all a saving throw's roll paid: what it kept aside, its uses, and the Inspiration the roller
// spent or the master's Legendary Resistance.
func (u *undoer) rollPaidBack(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	if err := u.saveRollBack(ctx, who, ev); err != nil {
		return err
	}
	if err := u.rollUsesBack(ctx, who, ev); err != nil { // a maneuver's use and a reroll's
		return err
	}
	if ev.Favor && who.CharacterID != "" {
		// The master's question about that spend has nothing left to refund.
		if err := favorBackOfRoll(ctx, u.c.q, u.c.session.CampaignID, who.CharacterID, ev.FavorPrompt); err != nil {
			return err
		}
	}
	if !ev.Resisted {
		return nil
	}
	if _, err := bumpCreatureSpent(ctx, u.c.q, who.ID, spentLegendaryResistance, -1); err != nil {
		return fmt.Errorf("give the Legendary Resistance back: %w", err)
	}
	return nil
}

// zoneSavePrompt is the question of a zone's saving throw for whoever answers it: the spell, the ability, what a
// failure does (the type of the damage, never the dice) and the roll. The DC is the master's and the caster's own
// player's.
func (wv *windowView) zoneSavePrompt(w playdb.ReactionWindow, reactor *playdb.Combatant, out *playv1.ReactionWindow) error {
	t := windowTriggerOf(w)
	p := &playv1.EffectSavePrompt{EffectId: t.Zone, ZoneId: t.Zone, ZoneReason: t.Phase, HandedToMaster: t.Handed, Skippable: wv.v.master}
	z := wv.zoneOfWindow(t)
	if z == nil {
		out.Prompt = &playv1.ReactionWindow_EffectSave{EffectSave: p}
		return nil
	}
	p.SourceNamePt, p.Ability, p.AbilityNamePt = wv.names(z.row.SpellKey), z.row.SaveAbility, wv.names("ability:"+z.row.SaveAbility)
	if owner, ok := wv.byID[z.row.OwnerID]; (ok && (wv.v.master || wv.v.owns(owner))) || (reactor != nil && wv.v.saveDCFor(*reactor)) {
		p.Dc = new(z.row.SaveDc)
	}
	p.TextPt = apiwords.ZoneSave(p.AbilityNamePt, wv.names(z.row.DamageType), z.def.Kind == zonedef.Prone, z.def.Kind == zonedef.Retch, z.def.Kind == zonedef.Restrain)
	if z.row.DamageDice != "" {
		p.DamageTypeNamePt, p.HalfOnSave = wv.names(z.row.DamageType), true
	}
	if reactor != nil {
		// A zone is a spell's: its save is against magic and what the spell imposes, as an effect's is.
		if err := wv.reactorSave(p, w.ID, *reactor, z.row.SaveAbility, against.Effect(z.row.SpellKey, nil), nil, false); err != nil {
			return err
		}
	}
	out.Prompt = &playv1.ReactionWindow_EffectSave{EffectSave: p}
	return nil
}

// zoneOfWindow is the zone a window asks about. The view reads the zones and then the windows, each through the pool,
// so a cast that commits between the two leaves a window whose zone the first read did not see: it is read again.
func (wv *windowView) zoneOfWindow(t windowTrigger) *zone {
	if z, kept := t.keptZone(); kept {
		return z
	}
	id := t.Zone
	if i := slices.IndexFunc(wv.d.zones, func(z *zone) bool { return z.row.ID == id }); i >= 0 {
		return wv.d.zones[i]
	}
	row, err := wv.s.queries.GetSpellZone(wv.ctx, playdb.GetSpellZoneParams{ID: id, EncounterID: wv.d.enc.ID})
	if err != nil {
		return nil
	}
	z, _ := readZone(row)
	return z
}
