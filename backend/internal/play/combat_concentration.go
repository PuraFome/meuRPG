package play

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/play/conditions"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
	"github.com/PuraFome/meuRPG/backend/internal/rules/reaction"
)

// The concentration save (SRD 5.1, Duration): a creature that takes damage while it
// concentrates makes a Constitution saving throw, DC 10 or half the damage, and
// loses the concentration on a failure; damage from several sources is a save for
// each, and one attack or one spell is one source. At 0 hit points the concentration
// ends with no save. A save is a reaction window of its own kind: the damage that
// opened it stays applied, and the turn waits for the owner's answer (the app's die,
// a typed d20 or "Deixar o mestre rolar por mim") or the master's.

// concentrationEnd marks the event of a concentration that ended at 0 hit points or because its
// caster was incapacitated, which the undo of what caused it takes back with it.
const concentrationEnd = "concentration_end"

// damageLanded is what a damage did to its target, for what follows it.
type damageLanded struct {
	attacker string // the combatant that dealt it, empty for a trap
	key      string // the attack or spell
	pending  playdb.PendingDamage
	hit      damageHit
	// dealer is who dealt it when the pending damage and the events written so far do not say: the caster of the
	// zone or of the effect that rolled it.
	dealer string
}

// afterDamage opens what a landed damage asks of its target: the end of a
// concentration at 0 hit points, or its saving throw. It runs in the transaction that
// applied the damage, once for each source of damage (a cast is one source).
func (s *Service) afterDamage(ctx context.Context, c *combatTx, target playdb.Combatant, d damageLanded) error {
	c.roller, c.dealer = cmp.Or(d.attacker, c.roller), d.attacker
	if d.pending.Healing || !d.hit.Applied {
		return nil
	}
	dealer := d.dealer
	if dealer == "" {
		var err error
		if dealer, err = s.dealerOf(ctx, c, d.pending); err != nil {
			return err
		}
	}
	if err := s.endEffectsOnDamage(ctx, c, &target, d.hit.Amount, dealer); err != nil {
		return err
	}
	if err := s.offerFeatureRiders(ctx, c, target, d); err != nil { // a push, a pull or a lasting effect of the attacker's features (combat_feature_riders.go)
		return err
	}
	if err := s.offerCreatureRider(ctx, c, target, d); err != nil { // the rider or the reminder of a creature's or a beast form's attack that hit (combat_creature_rider.go)
		return err
	}
	if err := s.hellishWindow(ctx, c, target, d); err != nil {
		return err
	}
	if err := s.effectDamageSaves(ctx, c, target, d); err != nil {
		return err
	}
	if isCreature(target) {
		return nil
	}
	if target.ConcentrationSpell == nil {
		return nil
	}
	return s.concentrationAfterDamage(ctx, c, target, d)
}

// concentrationAfterDamage is what a damage that landed on a concentrating target asks: the
// concentration ends at 0 hit points, or the save opens when the damage threatens it.
func (s *Service) concentrationAfterDamage(ctx context.Context, c *combatTx, target playdb.Combatant, d damageLanded) error {
	if after := d.hit.After; after != nil && after.HP == 0 {
		return s.endConcentrationAtZero(ctx, c, target, d.pending.ID)
	}
	if d.hit.ConcentrationDC <= 0 {
		return nil
	}
	taken, err := s.concentrationDamageTaken(ctx, c, target, d)
	if err != nil {
		return err
	}
	_, err = s.openConcentrationSave(ctx, c, target, windowTrigger{Actor: d.attacker, Key: d.key, Taken: taken, Pending: d.pending.ID})
	return err
}

// openConcentrationSave opens the window of the save a concentrating combatant owes for what trigger says it took.
func (s *Service) openConcentrationSave(ctx context.Context, c *combatTx, target playdb.Combatant, trigger windowTrigger) (w playdb.ReactionWindow, err error) {
	trigger.Target, trigger.Spell = target.ID, *target.ConcentrationSpell
	if trigger.HeldSpell, err = heldSpellOf(ctx, c, target); err != nil {
		return w, err
	}
	opened, err := s.openWindows(ctx, c, newGroup(), nil, []windowSpec{{kind: reaction.Concentration, reactor: &target, trigger: trigger}})
	if err != nil {
		return w, err
	}
	return opened[0], nil
}

// endConcentrationAtZero ends the concentration of a target the damage took to 0 hit points: it
// is incapacitated and loses the concentration with no save (SRD, Duration). group names the change
// that took it there (the pending damage, or the combatant the master adjusted), so that the undo of
// that change finds this event and takes it back with it; a change with no undo passes "".
func (s *Service) endConcentrationAtZero(ctx context.Context, c *combatTx, target playdb.Combatant, group string) error {
	ev := actionEvent{Round: c.enc.Round, Secret: target.Hidden, Actor: target.ID, Reaction: &reactionEvent{Kind: concentrationEnd, Group: group}}
	if err := s.stopConcentrating(ctx, c, target, &ev); err != nil {
		return err
	}
	return insertEvent(ctx, c, eventConditionsSet, &c.actorUserID, nil, ev)
}

// endedConcentration is a concentration an action ended by incapacitating its caster, with what went with it.
type endedConcentration struct {
	Combatant string      `json:"combatant"`
	Spell     string      `json:"spell"`
	Dismissed []string    `json:"dismissed,omitempty"`
	Unseated  []unseat    `json:"unseated,omitempty"`
	Marks     []markState `json:"marks,omitempty"`
}

// putConditions is the write of a combatant's conditions wherever one may be added: whoever they incapacitate stops
// concentrating (loseToIncapacity), and Unconscious brings Prone (withFall).
func (s *Service) putConditions(ctx context.Context, c *combatTx, who *playdb.Combatant, list []string, own *actionEvent, given ...string) (err error) {
	fell := false
	if own != nil { // the master's list: no immunity is asked, and no mount save, as for a Prone he marks
		list = withFall(who.Conditions, list)
		given = append(given, conditions.Without(list, who.Conditions)...) // what he marks is a source of its own
	} else if list, fell, err = c.fallFor(ctx, *who, list); err != nil {
		return err
	}
	if fell {
		c.fell = appendOnce(c.fell, who.ID)
	}
	if !slices.Contains(who.Conditions, unconscious) && slices.Contains(list, unconscious) { // Unconscious makes it fall
		given = append(given, contestrule.CondProne)
	}
	if err := writeConditions(ctx, c, who, list, given, nil); err != nil {
		return err
	}
	if err := s.loseToIncapacity(ctx, c, who, own); err != nil || !fell {
		return err
	}
	return s.riderProne(ctx, c, who.ID)
}

// asNow reads the combatant again: a change to several can, with the concentration of an earlier one, take effects off
// a later one, and a list read before that would write them back.
func asNow(ctx context.Context, c *combatTx, who playdb.Combatant) (playdb.Combatant, error) {
	cs, err := listCombatants(ctx, c)
	if now, ok := combatantByID(cs, who.ID); ok {
		return now, err
	}
	return who, err
}

// loseToIncapacity ends the concentration of a combatant whose conditions incapacitate it (SRD 5.1, Concentration), and
// returns a druid that falls unconscious to its own shape (SRD 5.1, Wild Shape).
func (s *Service) loseToIncapacity(ctx context.Context, c *combatTx, who *playdb.Combatant, own *actionEvent) error {
	if !(combat.Creature{Conditions: who.Conditions}).Incapacitated() {
		return nil
	}
	c.holdFall++
	defer func() { c.holdFall-- }()
	if err := s.breakConcentration(ctx, c, who, own); err != nil {
		return err
	}
	return s.endFormIfAsleep(ctx, c, *who, who.Conditions)
}

// breakConcentration ends the concentration of a combatant that can hold it no longer, if it has one.
// own is the event of an action that says the end itself (the master's conditions). With none, the end has its own
// line, and an action with an undo keeps in its event what ended, for the undo to put back.
func (s *Service) breakConcentration(ctx context.Context, c *combatTx, who *playdb.Combatant, own *actionEvent) error {
	if who.ConcentrationSpell == nil {
		return nil
	}
	was := *who
	who.ConcentrationSpell = nil
	if own != nil {
		return s.stopConcentrating(ctx, c, was, own)
	}
	ev := actionEvent{Round: c.enc.Round, Secret: was.Hidden || c.unheard, Actor: was.ID}
	undoable := slices.Contains(undoableKinds, c.kind)
	if undoable { // the undo walks past the line, as past the one of 0 hit points
		ev.Reaction = &reactionEvent{Kind: concentrationEnd}
	}
	if err := s.stopConcentrating(ctx, c, was, &ev); err != nil {
		return err
	}
	line, err := insertEventID(ctx, c, eventConditionsSet, &c.actorUserID, nil, ev)
	if err != nil || !undoable {
		return err
	}
	c.endedLines = append(c.endedLines, line)
	c.endedConcentrations = append(c.endedConcentrations, endedConcentration{
		Combatant: was.ID, Spell: ev.ConcEnded, Dismissed: ev.Dismissed, Unseated: c.stamped.Unseated, Marks: ev.MarksBefore,
	})
	return nil
}

// concentrationDamageTaken is the damage the save's DC comes from: the whole blow, what temporary hit
// points absorbed included, or, for the damage of a cast, the sum of every damage of the cast on the target.
func (s *Service) concentrationDamageTaken(ctx context.Context, c *combatTx, target playdb.Combatant, d damageLanded) (int32, error) {
	taken := d.hit.Amount
	if d.pending.CastID == nil {
		return taken, nil
	}
	all, err := c.q.ListCastPendingDamages(ctx, playdb.ListCastPendingDamagesParams{EncounterID: c.enc.ID, CastID: d.pending.CastID})
	if err != nil {
		return 0, fmt.Errorf("list the cast's pending damage: %w", err)
	}
	taken = 0
	for _, o := range all {
		if o.TargetID == target.ID && !o.Healing && o.Status == pendingApplied {
			taken += conv.OrZero(o.Taken)
		}
	}
	return taken, nil
}

// concentrationRollOf reads how a concentration save is answered: the app's die, a
// physical one, "leave it to the master" or the master's "keep".
func concentrationRollOf(msg *playv1.ResolveConcentrationSaveRequest) (in rollInput, handOver, keep bool, err error) {
	bad := func(text string) error { return connect.NewError(connect.CodeInvalidArgument, errors.New(text)) }
	switch roll := msg.GetRoll().(type) {
	case *playv1.ResolveConcentrationSaveRequest_RollInApp:
		if !roll.RollInApp {
			return in, false, false, bad("roll_in_app must be true")
		}
		in.inApp = true
	case *playv1.ResolveConcentrationSaveRequest_D20Face:
		in.typed = int(roll.D20Face)
		if in.typed < 1 || in.typed > 20 {
			return in, false, false, bad("d20_face must be 1 to 20")
		}
		if msg.SecondD20Face != nil {
			in.typedFaces = []int{in.typed, int(msg.GetSecondD20Face())}
		}
	case *playv1.ResolveConcentrationSaveRequest_HandToMaster:
		if !roll.HandToMaster {
			return in, false, false, bad("hand_to_master must be true")
		}
		handOver = true
	case *playv1.ResolveConcentrationSaveRequest_Keep:
		if !roll.Keep {
			return in, false, false, bad("keep must be true")
		}
		keep = true
	default:
		return in, false, false, bad("set roll_in_app, d20_face, hand_to_master or keep")
	}
	return in, handOver, keep, nil
}

// concentrationSources are the circumstances of a Constitution saving throw to keep a
// concentration. The prompt the player reads and the roll ResolveConcentrationSave makes both
// take them from here, so the number of d20 the sheet asks for is the number the roll needs.
func concentrationSources(creature combat.Creature) []combat.Source {
	return combat.SaveMode(combat.SaveScene{Creature: creature, Ability: "con", EffectVisible: true, KeepsConcentration: true})
}

// concentrationCall is a ResolveConcentrationSave request once it is read: who asks, the keys
// and ids it names, and how the save is answered.
type concentrationCall struct {
	m            authz.Membership
	key          string
	encID, winID string
	in           rollInput
	handOver     bool
	keep         bool
	// msg is the request, which the held roll keeps to answer again and whose extra die faces the roll reads.
	msg *playv1.ResolveConcentrationSaveRequest
}

// readConcentrationCall reads a ResolveConcentrationSave request, refusing in this order: the
// caller, the keys, the ids, the answer.
func readConcentrationCall(ctx context.Context, msg *playv1.ResolveConcentrationSaveRequest) (concentrationCall, error) {
	call := concentrationCall{msg: msg}
	var err error
	if call.m, err = heldMember(ctx, msg.GetCampaignId()); err != nil {
		return call, err
	}
	if err := refuseResistance(call.m, msg.GetUseLegendaryResistance()); err != nil {
		return call, err
	}
	if call.key, call.encID, err = parseCall(msg.GetIdempotencyKey(), msg.GetEncounterId()); err != nil {
		return call, err
	}
	if call.winID, err = parseCombatID(msg.GetWindowId(), "window"); err != nil {
		return call, err
	}
	call.in, call.handOver, call.keep, err = concentrationRollOf(msg)
	return call, err
}

// wantsResistance says the master asked for Legendary Resistance on a save that has a roll to resist.
func (c concentrationCall) wantsResistance() bool {
	return c.msg.GetUseLegendaryResistance() && !c.keep
}

// concentrationRun is what a try of the change leaves for the answer. A retry starts it over.
type concentrationRun struct {
	made   actionEvent
	result *playv1.ConcentrationSaveResult
	offer  *playv1.OutsideInspirationOffer // the d20 was rolled and kept for the Bardic Inspiration question
	lucky  *playv1.LuckyOffer              // or for the halfling's Lucky question, which comes first
	held   *playv1.HeldRollOffer           // the same question, in the one shape every held roll has
	quiet  bool                            // the window held nothing
	shown  string                          // the creature of an asked save that held nothing and is shown since
}

// ResolveConcentrationSave implements playv1connect.CombatServiceHandler.
func (s *Service) ResolveConcentrationSave(
	ctx context.Context,
	req *connect.Request[playv1.ResolveConcentrationSaveRequest],
) (*connect.Response[playv1.ResolveConcentrationSaveResponse], error) {
	call, err := readConcentrationCall(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	var run concentrationRun
	res, err := s.write(ctx, combatWrite{m: call.m, key: call.key, hash: idem.Hash(req.Msg), kind: eventConcentrationSaveRolled, encounterID: call.encID}, func(c *combatTx) (any, error) {
		run.result, run.offer, run.lucky, run.held = nil, nil, nil, nil
		return s.writeConcentrationSave(ctx, c, call, &run)
	})
	if err != nil {
		return nil, s.dbError(ctx, "resolve a concentration save", err)
	}
	return s.concentrationAnswer(ctx, call.m, res, &run)
}

// concentrationAnswer is the response of a save once the change is written: the question alone
// when the d20 was kept for one, else the encounter and the result.
func (s *Service) concentrationAnswer(ctx context.Context, m authz.Membership, res combatResult, run *concentrationRun) (*connect.Response[playv1.ResolveConcentrationSaveResponse], error) {
	if run.offer != nil || run.lucky != nil || run.held != nil { // only the held roll was written: the question is the whole answer
		out, err := s.finish(ctx, m, res, nil)
		if err != nil {
			return nil, err
		}
		return connect.NewResponse(&playv1.ResolveConcentrationSaveResponse{Encounter: out, InspirationOffer: run.offer, LuckyOffer: run.lucky, HeldRollOffer: run.held}), nil
	}
	out, err := s.finish(ctx, m, res, func(ctx context.Context, d *encounterData) {
		// A window that held the combat is told to everyone. Of one that held nothing, the readers of what ended hear, and, for
		// an asked save of a creature shown since, those who see it.
		switch read := res.released; {
		case run.shown != "":
			read.see(run.shown)
			s.publishReaders(ctx, m.CampaignID, d, read)
		case run.quiet:
			s.publishReaders(ctx, m.CampaignID, d, read)
		default:
			s.publishEncounterChanged(ctx, m.CampaignID, d.enc)
		}
		s.publishLogChanged(ctx, m.CampaignID, d.enc.ID, !run.made.Secret && !run.made.AttackerHidden)
	})
	if err != nil {
		return nil, err
	}
	result := run.result
	if result == nil && res.repeated {
		result = concentrationResultOfRetry(res.payload)
		if err := s.hideRetryDC(ctx, m, result); err != nil {
			return nil, err
		}
	}
	if result != nil {
		result.SpellNamePt = s.namesFor(ctx, m.CampaignID)(result.SpellKey)
	}
	return connect.NewResponse(&playv1.ResolveConcentrationSaveResponse{Encounter: out, Result: result}), nil
}

// hideRetryDC zeroes the DC of a retried result for a member the table's rules do not show it to.
func (s *Service) hideRetryDC(ctx context.Context, m authz.Membership, result *playv1.ConcentrationSaveResult) error {
	if result == nil || heldViewerIsMaster(ctx, m) {
		return nil
	}
	rules, err := s.tableRules(ctx, nil, m.CampaignID)
	if err != nil {
		return s.dbError(ctx, "read the table's rules", err)
	}
	if !rules.ShowSaveDC {
		result.Dc = 0
	}
	return nil
}

// concentrationResultOfRetry is the result of a save that a retry of the same request asks for again: read back from the
// event the first time wrote, with the same numbers (nil when the event is not a save's).
func concentrationResultOfRetry(payload []byte) *playv1.ConcentrationSaveResult {
	var ev actionEvent
	if err := json.Unmarshal(payload, &ev); err != nil || ev.Reaction == nil {
		return nil
	}
	return concentrationResultOf(ev)
}

// concentrationResultOf is the result a written save's event tells: the DC, whether the concentration was kept and, when
// the d20 was rolled, the dice with the Bardic Inspiration die and the d20 Lucky rolled again.
func concentrationResultOf(ev actionEvent) *playv1.ConcentrationSaveResult {
	re := ev.Reaction
	out := &playv1.ConcentrationSaveResult{Dc: re.SaveDC, Kept: re.Kept, SpellKey: re.concentrationSpell(), Resisted: ev.Resisted, ResistedLeft: ev.ResistLeft}
	if ev.D20 == 0 { // kept with no roll
		return out
	}
	faces := []int32{ev.D20}
	if ev.D20B != 0 { // two d20, in the order they were rolled: the one that counted is Counted
		faces = []int32{ev.D20, ev.D20B}
		if ev.Counted == 1 {
			faces = []int32{ev.D20B, ev.D20}
		}
	}
	out.Save = ev.Mark(diceRoll(clamp32(len(faces), 1, 2), 20, faces, re.SaveBonus, ev.Total, ev.Physical))
	out.Save.CountedIndex = ev.Counted
	out.Save.Rerolled = ev.rerolls()
	out.BonusDice = bonusDiceOf(ev)
	return out
}

// writeConcentrationSave is the change of a concentration save, in the transaction: the window,
// the answer (kept, or rolled), the end of the concentration on a failure, the window closed
// and the event.
func (s *Service) writeConcentrationSave(ctx context.Context, c *combatTx, call concentrationCall, run *concentrationRun) (any, error) {
	if err := notEnded(c.enc); err != nil {
		return nil, err
	}
	w, reactor, err := s.windowToAnswer(ctx, c, call.m, call.winID)
	if err != nil {
		return nil, err
	}
	master := call.m.Role == authz.RoleMaster
	t, err := concentrationTriggerOf(w, call, master, reactor)
	if err != nil {
		return nil, err
	}
	if call.handOver {
		return nil, s.handSaveToMaster(ctx, c, w, t)
	}
	legendary, err := s.legendaryResistOpen(ctx, c, reactor, call.wantsResistance())
	if err != nil {
		return nil, err
	}
	dc := clamp32(reaction.ConcentrationDC(int(t.Taken)), 0, math.MaxInt32)
	ev := actionEvent{Round: c.enc.Round, Secret: reactor.Hidden, Actor: reactor.ID, Target: t.Actor, Key: t.Key, Pending: t.Pending}
	c.hushAnswer(t, &ev)
	ev.Reaction = &reactionEvent{Kind: string(reaction.Concentration), Window: w.ID, ByMaster: master, Spell: t.Spell, Held: t.HeldSpell, SaveDC: dc}
	kept, err := s.concentrationOutcome(ctx, c, call, reactor, t, &ev, run)
	if err != nil {
		return nil, err
	}
	if run.offer != nil || run.lucky != nil || run.held != nil { // the d20 is kept for a question: only the held roll is written
		return nil, nil
	}
	if kept, err = legendary.resistConcentration(ctx, c, reactor, kept, &ev, run); err != nil {
		return nil, err
	}
	if err := s.endIfFailed(ctx, c, reactor, kept); err != nil {
		return nil, err
	}
	if _, err := s.closeWindow(ctx, c, w, windowAnswered, reaction.ReasonNone, windowOutcome{ByMaster: master, Used: true}, ""); err != nil {
		return nil, err
	}
	if err := errors.Join(touch(ctx, c), keepOtherSide(ctx, c, w, &ev)); err != nil {
		return nil, err
	}
	c.characterID = &reactor.CharacterID
	run.made, run.quiet, run.shown = ev, t.Quiet, shownSince(w, t, reactor.ID)
	return ev, nil
}

// shownSince is the creature of a window that held nothing when it was opened and is answered as one that did not, "" for
// any other window.
func shownSince(w playdb.ReactionWindow, t windowTrigger, reactor string) string {
	if windowTriggerOf(w).Quiet && !t.Quiet {
		return reactor
	}
	return ""
}

// concentrationTriggerOf is the trigger of a concentration window, refused when the window is of another
// kind or the answer is not the answering member's to give.
func concentrationTriggerOf(w playdb.ReactionWindow, call concentrationCall, master bool, reactor playdb.Combatant) (windowTrigger, error) {
	if w.Kind != string(reaction.Concentration) {
		return windowTrigger{}, connect.NewError(connect.CodeInvalidArgument, errors.New("this window is not a concentration save: use AnswerReaction"))
	}
	t := windowTriggerOf(w)
	t.Quiet = t.Quiet && (call.handOver || !t.Asked || reactor.Hidden) // an ask's mark follows the creature as it is now
	return t, refuseSaveAnswer(t, master, call.keep, call.handOver)
}

// concentrationOutcome is the save of the window: kept as it is (the master's word) or rolled. It answers
// whether the concentration is kept, and puts the result in run with the DC only for who reads it: the
// master, and the answering member when the table shows the DC of a saving throw.
func (s *Service) concentrationOutcome(ctx context.Context, c *combatTx, call concentrationCall, reactor playdb.Combatant, t windowTrigger, ev *actionEvent, run *concentrationRun) (bool, error) {
	dc := ev.Reaction.SaveDC
	kept := true
	if call.keep {
		ev.Reaction.Kept = true
		run.result = &playv1.ConcentrationSaveResult{Dc: dc, Kept: true, SpellKey: t.concentrationSpell()}
	} else {
		var err error
		if kept, err = s.rollConcentration(ctx, c, call, reactor, t, dc, ev, run); err != nil {
			return false, err
		}
	}
	if run.result != nil && !heldViewerIsMaster(ctx, call.m) && !c.rules.ShowSaveDC {
		run.result.Dc = 0
	}
	return kept, nil
}

// endIfFailed ends the concentration of a save that was not kept.
func (s *Service) endIfFailed(ctx context.Context, c *combatTx, reactor playdb.Combatant, kept bool) error {
	if kept {
		return nil
	}
	return s.loseConcentration(ctx, c, reactor)
}

// loseConcentration ends the concentration, and the spell with it, of a creature that failed its
// save: the line of the log says what stopped (written before the save's own event, as a cast's
// creatures are).
func (s *Service) loseConcentration(ctx context.Context, c *combatTx, reactor playdb.Combatant) error {
	// The save the master asked and rolled at once has an undo, so its event keeps what ended (breakConcentration).
	if c.kind == eventConcentrationSaveAsked {
		return s.breakConcentration(ctx, c, &reactor, nil)
	}
	stop := actionEvent{Round: c.enc.Round, Secret: reactor.Hidden || c.unheard, Actor: reactor.ID}
	if err := s.stopConcentrating(ctx, c, reactor, &stop); err != nil {
		return err
	}
	return insertEvent(ctx, c, eventConditionsSet, &c.actorUserID, nil, stop)
}

// rollConcentration checks the way of rolling, takes the save's d20 from the gate and writes what it
// showed in the event. It answers whether the concentration is kept, unless the gate kept the d20 for a
// question instead (the offers are in run, and only the held roll is written).
func (s *Service) rollConcentration(
	ctx context.Context, c *combatTx, call concentrationCall,
	reactor playdb.Combatant, t windowTrigger, dc int32, ev *actionEvent, run *concentrationRun,
) (bool, error) {
	if call.m.Role != authz.RoleMaster {
		if err := s.mustRollThisWay(ctx, c.tx, call.m, call.in); err != nil {
			return false, err
		}
	}
	save, err := s.saveOf(ctx, c.tx, c.session.CampaignID, reactor, "con")
	if err != nil {
		return false, err
	}
	// The saving throw has a mode like any other (SRD 5.1): exhaustion 3 or more is
	// disadvantage on saving throws. Haste's advantage is on Dexterity saves only, so it
	// does not reach this Constitution save.
	states, err := s.readStatesAt(ctx, c.tx, c.enc.ID, nil)
	if err != nil {
		return false, err
	}
	sheet, err := s.sheetOf(ctx, c.tx, c.session.CampaignID, reactor)
	if err != nil {
		return false, err
	}
	fv, err := s.concentrationFavor(ctx, c, call, reactor, states, sheet.Traits)
	if err != nil {
		return false, err
	}
	mode := fv.Mode
	ev.Favor, ev.FavorPrompt = fv.Used, fv.Prompt
	save = withRollBonus(save, states, reactor.ID, "con")
	// A player's character that holds a Bardic Inspiration die has the d20 kept until the player
	// answers (no result is written yet, only the held row, which moves the number once); the answer brings it back with the die added. So
	// has a halfling's d20 that shows a 1, for the Lucky question first.
	spec := saveSpec(call.m, heldConcentrationSave, reactor, call.key, call.msg, call.in, save.Bonus, mode, sheet.Traits)
	spec.FavorSpent, spec.FavorPrompt = fv.Used, fv.Prompt
	// Indomitable (held_indomitable.go): the dice an effect adds after the gate move the total, so the roller may not
	// know the result yet, as when the table hides the DC.
	extras := len(effectDiceFor(states, reactor.ID, rules.RollAppliesSave)) > 0 || call.msg.GetManeuverKey() != ""
	spec.Save = &saveRule{DC: int(dc), Blind: !c.rules.ShowSaveDC || extras}
	gate, err := s.heldGate(ctx, s.inspirationGate(c), spec)
	if err != nil {
		return false, err
	}
	if gate.Held != nil {
		run.offer, run.lucky, run.held = s.outsideOffers(ctx, c.tx, gate.Held)
		return false, nil
	}
	// Bênção and Perdição add their die to the saving throw (SRD 5.1).
	own, err := s.maneuverDice(ctx, c.tx, c.session.CampaignID, reactor.CharacterID, call.msg.GetManeuverKey(), rules.ManeuverSave, "", "con")
	if err != nil {
		return false, err
	}
	extra, delta, err := s.rollEffectDice(call.in, append(effectDiceFor(states, reactor.ID, rules.RollAppliesSave), own...), call.msg.GetExtraDieFaces())
	if err != nil {
		return false, err
	}
	if err := s.spendOnceEffects(ctx, c, extra); err != nil {
		return false, err
	}
	if ev.ManeuverSpent, err = s.spendManeuverDice(ctx, c, reactor.CharacterID, extra); err != nil {
		return false, err
	}
	return recordConcentrationRoll(ev, run, gate, save.Bonus, delta, dc, t.concentrationSpell()), nil
}

// concentrationFavor spends the Inspiration the save asked for, over the modes the save has before it.
func (s *Service) concentrationFavor(ctx context.Context, c *combatTx, call concentrationCall, reactor playdb.Combatant, states map[string][]playdb.CombatantState, traits link.Traits) (favorUse, error) {
	creature, _, err := s.saveCreature(ctx, c.tx, c.session.CampaignID, reactor, s.sunOnce(ctx, c.q, c.enc, append(c.held, reactor)...), states, traits)
	if err != nil {
		return favorUse{}, err
	}
	return s.favorOnSave(ctx, s.inspirationGate(c), call.m, reactor, heldConcentrationSave, call.key, call.msg.GetSpendFavor(), states, concentrationSources(creature), true)
}

// recordConcentrationRoll writes what the save showed in the event and the result, and answers
// whether the concentration is kept: the d20 and the dice the effects added reach the DC.
func recordConcentrationRoll(ev *actionEvent, run *concentrationRun, gate gateResult, bonus, delta int, dc int32, spell string) bool {
	roll := gate.Roll
	bonusFace := 0
	if gate.Bonus != nil && gate.Indomitable == nil {
		bonusFace = int(gate.Bonus.Face) // the die the player added after rolling (a reroll leaves it out of the total)
	}
	total := roll.Total + delta
	kept := total >= int(dc)
	re := ev.Reaction
	re.SaveD20, re.SaveBonus, re.Saved, re.Kept = clamp32(roll.Face(), 1, 20), conv.Int32(bonus+delta+bonusFace), kept, kept
	ev.D20, ev.Modifier, ev.Total, ev.Physical = re.SaveD20, re.SaveBonus, conv.Int32(total), roll.Physical
	ev.D20B, ev.Counted = clamp32(roll.otherFace(), 0, 20), clamp32(roll.Index, 0, 1)
	ev.countedRoll = countedOf(roll)
	ev.Lucky, ev.Indomitable = gate.Lucky, gate.Indomitable // the d20 rolled again: the log says "Sortudo: 1 → 14"
	ev.D20Reroll = rerollUse(gate.Lucky)
	run.result = &playv1.ConcentrationSaveResult{
		Save: ev.Mark(diceRoll(clamp32(len(roll.Faces), 1, 2), 20, faces32(roll.Faces), re.SaveBonus, ev.Total, roll.Physical)), Dc: dc, Kept: kept, SpellKey: spell,
	}
	run.result.Save.CountedIndex = ev.Counted
	run.result.Save.Rerolled = rerollsOf(gate.Lucky, gate.Indomitable)
	if gate.Bonus != nil {
		run.result.BonusDice = []*playv1.BonusDie{gate.Bonus}
		ev.Res = &resourceEvent{Kind: resBardicUse, Sides: gate.Bonus.Sides, Face: gate.Bonus.Face} // a retry reads the die back from here
	}
	return kept
}
