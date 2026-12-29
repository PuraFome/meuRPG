package play

import (
	"context"
	"fmt"
	"slices"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	maplink "github.com/PuraFome/meuRPG/backend/internal/maps/link"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dice"
	"github.com/PuraFome/meuRPG/backend/internal/play/advantage"
	"github.com/PuraFome/meuRPG/backend/internal/play/against"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
	"github.com/PuraFome/meuRPG/backend/internal/play/critrule"
	"github.com/PuraFome/meuRPG/backend/internal/play/floors"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/traprolls"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// A trap fired in a combat (MR-035). The maps module owns
// the trap (where it is, whether it is armed, who knows it); this file is the
// combat's side of it: who the trap catches and what the dice do to each combatant.
// The hook of a move is in combat_traps_move.go, the undo in combat_undo_kinds.go.
//
// How a trap fires in a combat:
//
//   - A player's character or a creature of one ends its move on a square of the
//     area, or the straight move runs into the area and stops on its first square
//     (Terrain.MoveUntil with the area as stopAt), or a jump lands in it. An NPC
//     never fires a trap by walking. The master's move of a player's character or
//     creature counts as a landing. MoveCombatant calls the hook (trapHook) at
//     three points.
//   - The master fires any trap by hand (PlayService.FireTrap) and picks who is
//     caught.
//   - The effect is rolled by the server (play/traprolls). Damage to an NPC or a
//     creature lands at once, conditions go on the combatants, and damage to a
//     player's character is a pending damage that waits for the master (RN-02).
//   - The firing is one event, `trap_triggered`, with everything an undo needs: the
//     master's "Desfazer" puts the trap, the hit points, the conditions and the
//     pending damages back. A move that fired a trap writes two events (the move,
//     then the firing), so the master takes the firing back first.

// trapFireEvent is the payload of `trap_triggered` (IDs and numbers only, no name:
// docs/privacy.md), and what a combat's undo and log read back.
type trapFireEvent struct {
	PointID string `json:"point_id"`
	MapID   string `json:"map_id"`
	// PrevState and PrevTriggeredAt are the trap's state before the firing: the
	// undo puts them back.
	PrevState       string     `json:"prev_state"`
	PrevTriggeredAt *time.Time `json:"prev_triggered_at,omitempty"`
	// Manual says the master fired it. ExtendsID is the firing this one adds creatures
	// to (the master picks who is caught, D5): the trap is not triggered again, and an
	// undo takes back only the creatures it added.
	Manual    bool   `json:"manual,omitempty"`
	ExtendsID string `json:"extends_id,omitempty"`
	// Part says this event holds the creatures that did not fit the firing's own
	// event (the payload is capped): it extends the firing, and an undo takes it
	// back together with the events of the same firing.
	Part bool `json:"part,omitempty"`
	// Held says the fall damage waited for a Feather Fall: the firing cannot be
	// undone any more once the damage lands.
	Held bool `json:"held,omitempty"`
	// Caught is what happened to each creature the trap caught, in order. In a
	// combat the target is a combatant; outside one, a character.
	Caught []trapCaughtEvent `json:"caught,omitempty"`
}

// trapCaughtEvent is what a trap did to one creature.
type trapCaughtEvent struct {
	Target    string `json:"target_id"`
	Character string `json:"character_id,omitempty"`
	// Player says the target is a player's character: its damage waits for the
	// master.
	Player bool `json:"player,omitempty"`
	// Hidden says the master had hidden the target when the trap fired: its line is
	// never the players', even after the master reveals it (RN-10).
	Hidden  bool              `json:"hidden,omitempty"`
	Attacks []trapAttackEvent `json:"attacks,omitempty"`
	Saves   []saveRoll        `json:"saves,omitempty"` // one, or one for each hit of a trap that asks it of the creatures it hit
	// SaveSources are the circumstances of the creature's saving throws (the same for each of them).
	SaveSources []sourceRec       `json:"save_sources,omitempty"`
	Damages     []trapDamageEvent `json:"damages,omitempty"`
	// Conditions are the keys the trap gave; in a combat CondBefore are the
	// combatant's conditions before, which the undo puts back (CondSet).
	Conditions []string `json:"conditions,omitempty"`
	// On a map with the fog of war, Fogged says an NPC was caught and SeenBy lists the
	// players (user IDs) who saw it then: the firing is public, the NPC's part of its
	// line is theirs alone (combat_fog_stamp.go).
	Fogged       bool     `json:"fogged,omitempty"`
	SeenBy       []string `json:"seen_by,omitempty"`
	CondSet      bool     `json:"cond_set,omitempty"`
	CondBefore   []string `json:"cond_before,omitempty"`
	EffectsSpent []string `json:"effects_spent,omitempty"`
}

// trapAttackEvent is one attack of the trap at a creature.
type trapAttackEvent struct {
	D20      int32  `json:"d20"`
	Modifier int32  `json:"modifier"`
	Total    int32  `json:"total"`
	Outcome  string `json:"outcome"`
	TargetAC int32  `json:"target_ac,omitempty"` // the master's alone
	// The attack rolled with advantage or disadvantage: the other d20, which of the two
	// came first (D20 is the die that counts) and the circumstances.
	D20B    int32       `json:"d20_b,omitempty"`
	Counted int32       `json:"counted,omitempty"`
	Mode    string      `json:"mode,omitempty"`
	Sources []sourceRec `json:"sources,omitempty"`
}

// sourceRec is a circumstance of a roll as an event keeps it: the kind, the side
// it favors and the condition it comes from.
type sourceRec struct {
	Kind      string `json:"k"`
	Effect    int    `json:"e"`
	Condition string `json:"c,omitempty"`
	Hidden    bool   `json:"h,omitempty"` // a player reads "Outra fonte": the master hides the effect (RN-10)
	Shown     bool   `json:"s,omitempty"` // an effect's own advantage or disadvantage the player may read; with neither flag it reads as hidden
}

// sourceRecs are the circumstances of a roll as its event keeps them, the ones hide says marked (RN-10).
func sourceRecs(sources []combat.Source, hide func(combat.Source) bool) []sourceRec {
	var out []sourceRec
	for _, s := range sources {
		hidden := hide != nil && hide(s)
		out = append(out, sourceRec{Kind: s.Kind, Effect: int(s.Effect), Condition: s.Condition, Hidden: hidden, Shown: !hidden && advantage.FromEffect(s)})
	}
	return out
}

// shownRecs writes the circumstances for the viewer who may read them.
func shownRecs(recs []sourceRec, names func(string) string, master bool) []*playv1.AdvantageSource {
	var sources []combat.Source
	hidden := map[combat.Source]bool{}
	for _, r := range recs {
		src := combat.Source{Kind: r.Kind, Effect: combat.RollMode(r.Effect), Condition: r.Condition}
		sources, hidden[src] = append(sources, src), r.Hidden || !r.Shown && advantage.FromEffect(src)
	}
	hide := func(src combat.Source) bool { return !master && (hidden[src] || advantage.HidesFromPlayers(src)) }
	return advantage.ShownSourcesHiding(sources, names, hide)
}

// trapDamageEvent is one damage part rolled for a creature: the roll, and what it
// did (damageHit: where it waits, what landed at once, what an undo puts back).
type trapDamageEvent struct {
	damageHit
	Type      string  `json:"damage_type"`
	DiceCount int32   `json:"dice_count,omitempty"`
	DiceSides int32   `json:"dice_sides,omitempty"`
	Bonus     int32   `json:"bonus,omitempty"`
	Faces     []int32 `json:"faces,omitempty"`
	RollTotal int32   `json:"roll_total"`
	Critical  bool    `json:"critical,omitempty"`
	// CriticalMax is what the table's critical rule added without rolling (already
	// in RollTotal); MaxRule says the table's rule was "máximo mais uma rolagem".
	CriticalMax int32 `json:"critical_max,omitempty"`
	MaxRule     bool  `json:"critical_max_rule,omitempty"`
}

// trapD20 and trapDice are the server's rolls for a trap: always in the app (the
// trap is the master's; the table's own dice are for the players' rolls, RN-18).
func (s *Service) trapD20() (int, error) {
	face, _, err := s.d20(rollInput{inApp: true}, 0)
	return face, err
}

func (s *Service) trapDice(e dice.Expr) (dice.Result, error) {
	res, err := dice.Roll(s.roller, e)
	if err != nil {
		return dice.Result{}, fmt.Errorf("roll the trap's damage: %w", err)
	}
	return res, nil
}

// trapTargetsOf works out what the arithmetic needs of each combatant caught: its
// armor class when the trap attacks, and its saving throw bonus when it asks one.
func (s *Service) trapTargetsOf(ctx context.Context, tx pgx.Tx, campaignID string, trap maplink.Trap, effect *rulesv1.TrapEffect, caught []playdb.Combatant, sun sunReading, states map[string][]playdb.CombatantState) ([]trapTarget, error) {
	ability := traprolls.SaveAbility(effect)
	out := make([]trapTarget, len(caught))
	for i, c := range caught {
		if err := s.trapTargetOf(ctx, tx, campaignID, trap, effect, c, sun, states, ability, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// trapTargetOf is what the trap's roll needs of one caught combatant: its modes, its armor class and its save.
func (s *Service) trapTargetOf(ctx context.Context, tx pgx.Tx, campaignID string, trap maplink.Trap, effect *rulesv1.TrapEffect, c playdb.Combatant, sun sunReading, states map[string][]playdb.CombatantState, ability string, out *trapTarget) error {
	out.ID = c.ID
	if err := s.trapModesOf(ctx, tx, campaignID, trap, c, sun, states, ability, against.TrapSave(effect), out); err != nil {
		return err
	}
	if traprolls.NeedsAC(effect) {
		sheet, err := s.sheetOf(ctx, tx, campaignID, c)
		if err != nil {
			return err
		}
		out.ArmorClass = combat.FinalArmorClass(int(c.EffectAcMin), sheet.ArmorClass, int(c.AcBonus), int(c.EffectAcBonus))
	}
	if ability != "" {
		save, err := s.saveOf(ctx, tx, campaignID, c, ability)
		if err != nil {
			return err
		}
		save = withRollBonus(save, states, c.ID, ability)
		out.Save, out.SaveKnown = save.Bonus, save.Known
	}
	return nil
}

// fireInCombat fires the trap on the combatants it caught, inside the change's
// transaction, and returns the event: the trap is marked triggered (public from
// now on), the effect is rolled, and each result lands where it belongs. The
// caller writes the event and touches the combat. maplink.ErrTrapNotArmed comes
// back as it is.
func (s *Service) fireInCombat(ctx context.Context, c *combatTx, trap maplink.Trap, caught []playdb.Combatant, manual bool, extends string) (*trapFireEvent, error) {
	ev := &trapFireEvent{PointID: trap.PointID, MapID: trap.MapID, Manual: manual, ExtendsID: extends}
	prev, err := s.triggerInCombat(ctx, c, trap, ev)
	if err != nil {
		return nil, err
	}
	return ev, s.landTrap(ctx, c, trap, prev, ev, caught)
}

// landTrap rolls a firing that has started (triggerInCombat) against the combatants it caught, and lands each result.
func (s *Service) landTrap(ctx context.Context, c *combatTx, trap, prev maplink.Trap, ev *trapFireEvent, caught []playdb.Combatant) error {
	outcomes, err := s.rollTrapInCombat(ctx, c, trap, prev.Spec.GetEffect(), caught)
	if err != nil {
		return err
	}
	fallWins, err := s.trapFallWindows(ctx, c, prev, caught, outcomes, ev.PointID)
	if err != nil {
		return err
	}
	holdFall := len(fallWins) > 0
	for i, o := range outcomes {
		cc, err := s.caughtInCombat(ctx, c, ev.PointID, caught[i], o, holdFall)
		if err != nil {
			return err
		}
		if err := noteTrapLasting(ctx, c, prev.Spec.GetEffect(), cc); err != nil {
			return err
		}
		ev.Caught = append(ev.Caught, cc)
	}
	if holdFall {
		ev.Held = true
		if _, err := s.openWindows(ctx, c, newGroup(), nil, fallWins); err != nil {
			return err
		}
	}
	return nil
}

// triggerFiredTrap marks the trap triggered, unless the firing extends another (which already
// did), and writes into the event the state the undo puts back. It returns the trap as it was
// before.
func (s *Service) triggerFiredTrap(ctx context.Context, c *combatTx, trap maplink.Trap, ev *trapFireEvent) (maplink.Trap, error) {
	if ev.ExtendsID != "" {
		return trap, nil
	}
	prev, err := s.traps.TriggerTrap(ctx, c.tx, c.session.CampaignID, trap.MapID, trap.PointID, c.now)
	if err != nil {
		return trap, err
	}
	ev.PrevState, ev.PrevTriggeredAt = prev.State, prev.TriggeredAt
	return prev, nil
}

// triggerInCombat is triggerFiredTrap for a firing in a combat: a trap deleted meanwhile is simply
// not armed. maplink.ErrTrapNotArmed is the caller's to turn into an answer.
func (s *Service) triggerInCombat(ctx context.Context, c *combatTx, trap maplink.Trap, ev *trapFireEvent) (maplink.Trap, error) {
	prev, err := s.triggerFiredTrap(ctx, c, trap, ev)
	if connect.CodeOf(err) == connect.CodeNotFound {
		err = maplink.ErrTrapNotArmed // deleted meanwhile: it is simply not there
	}
	return prev, err
}

// rollTrapInCombat rolls the effect against the combatants caught, and ends the effects whose
// die a saving throw used.
func (s *Service) rollTrapInCombat(ctx context.Context, c *combatTx, trap maplink.Trap, effect *rulesv1.TrapEffect, caught []playdb.Combatant) ([]trapOutcome, error) {
	states, err := s.readStatesAt(ctx, c.tx, c.enc.ID, nil)
	if err != nil {
		return nil, err
	}
	targets, err := s.trapTargetsOf(ctx, c.tx, c.session.CampaignID, trap, effect, caught, s.sunOnce(ctx, c.q, c.enc, caught...), states)
	if err != nil {
		return nil, err
	}
	for i, who := range caught {
		unseen, err := c.unseenByRider(ctx, who)
		if err != nil {
			return nil, err
		}
		targets[i].Hide = hiddenToRoller(states, who, unseen)
	}
	outcomes, err := traprolls.Resolve(effect, targets, critrule.RuleOf(c.rules), s.trapD20, s.trapDice, s.trapExtraDice)
	if err != nil {
		return nil, err
	}
	if err := s.spendTrapDice(ctx, c, outcomes); err != nil {
		return nil, err
	}
	return outcomes, nil
}

// trapFallWindows are the windows a pit's fall can be slowed in by a Feather Fall or a monk's Slow Fall
// (PM-04): its damage waits for them when somebody can answer. outcomes are the rolls of the caught,
// in the same order.
func (s *Service) trapFallWindows(ctx context.Context, c *combatTx, prev maplink.Trap, caught []playdb.Combatant, outcomes []trapOutcome, pointID string) ([]windowSpec, error) {
	fall := s.fallDepth(prev)
	if fall <= 0 || len(caught) == 0 {
		return nil, nil
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, err
	}
	return s.fallWindows(ctx, c, cs, caught, fallDamagesOf(caught, outcomes), pointID, fall)
}

// caughtInCombat is what the trap did to one combatant: its attacks and saves as the event keeps
// them, the conditions it gave, and each damage part where it lands. who is a copy that follows
// the combatant's hit points and conditions from one part to the next.
func (s *Service) caughtInCombat(ctx context.Context, c *combatTx, pointID string, who playdb.Combatant, o trapOutcome, hold bool) (trapCaughtEvent, error) {
	cc := trapCaughtEvent{Target: who.ID, Character: who.CharacterID, Player: who.Kind == kindPlayer, Hidden: who.Hidden}
	for _, a := range o.Attacks {
		cc.Attacks = append(cc.Attacks, trapAttackEventOf(a, o.Target))
	}
	if len(o.Attacks) > 0 {
		var err error
		if cc.EffectsSpent, err = s.spendAttackEffects(ctx, c, "", who.ID); err != nil {
			return trapCaughtEvent{}, err
		}
	}
	cc.Saves = savesEventOf(o.Saves)
	cc.SaveSources = sourceRecs(o.Target.SaveSources, o.Target.Hide)
	if err := giveTrapConditions(ctx, c, &cc, &who, o.Conditions); err != nil {
		return trapCaughtEvent{}, err
	}
	for _, d := range o.Damages {
		if d.Amount <= 0 && !d.Half {
			continue // a roll of 0 has nothing to apply
		}
		de, err := s.trapDamageInCombat(ctx, c, pointID, &who, d, hold)
		if err != nil {
			return trapCaughtEvent{}, err
		}
		cc.Damages = append(cc.Damages, de)
	}
	return cc, nil
}

// giveTrapConditions puts the conditions the trap gives on the combatant, and keeps in the event
// the ones it had before, which the undo puts back. One it has already is a second source when an effect gives it.
func giveTrapConditions(ctx context.Context, c *combatTx, cc *trapCaughtEvent, who *playdb.Combatant, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	now, err := asNow(ctx, c, *who)
	if err != nil {
		return err
	}
	*who = now
	merged, given := slices.Clone(who.Conditions), []string{}
	for _, k := range keys {
		if immune, err := c.immuneToCondition(ctx, *who, k); err != nil {
			return err
		} else if immune {
			continue
		}
		merged, given = traprolls.AppendOnce(merged, k), append(given, k)
	}
	cc.Conditions = keys
	if slices.Equal(merged, who.Conditions) {
		return writeConditions(ctx, c, who, merged, given, nil) // a second source of what an effect gives
	}
	cc.CondSet, cc.CondBefore = true, who.Conditions
	wasProne := slices.Contains(who.Conditions, contestrule.CondProne)
	if err := c.svc.putConditions(ctx, c, who, merged, nil, given...); err != nil {
		return err
	}
	if !wasProne && slices.Contains(merged, contestrule.CondProne) { // a rider knocked prone owes a save (combat_mount_save.go)
		return c.svc.riderProne(ctx, c, who.ID)
	}
	return nil
}

// attackOutcome is how an event words the result of an attack roll.
func attackOutcome(a traprolls.AttackRoll) string {
	switch {
	case a.Hit && a.Critical:
		return outcomeCrit
	case a.Hit:
		return outcomeHit
	}
	return outcomeMiss
}

// trapAttackEventOf is an attack roll at the target as the event keeps it.
func trapAttackEventOf(a traprolls.AttackRoll, t trapTarget) trapAttackEvent {
	sources := t.AttackSources
	if a.Later {
		sources = t.Later.Sources
	}
	return trapAttackEvent{
		D20: conv.Int32(a.D20), Modifier: conv.Int32(a.Bonus), Total: conv.Int32(a.Total), Outcome: attackOutcome(a), TargetAC: conv.Int32(a.ArmorClass),
		D20B: conv.Int32(a.Other), Counted: conv.Int32(a.Counted), Mode: advantage.ModeKey(a.Mode), Sources: sourceRecs(sources, t.Hide),
	}
}

// fallDepth is the depth in feet of the pit a trap is, 0 for any other trap.
func (s *Service) fallDepth(t maplink.Trap) int32 {
	if s.traps == nil || t.Spec.GetPresetKey() == "" {
		return 0
	}
	return clamp32(s.traps.FallFt(t.Spec.GetPresetKey()), 0, 200)
}

// savesEventOf are the rolled saving throws as the event keeps them.
func savesEventOf(rs []trapSaveRoll) []saveRoll {
	var out []saveRoll
	for _, r := range rs {
		out = append(out, saveRoll{
			D20: conv.Int32(r.D20), Bonus: conv.Int32(r.Bonus), Total: conv.Int32(r.Total), DC: conv.Int32(r.Dc), Saved: r.Saved, Unknown: !r.Known, Extra: r.Extra,
			D20B: conv.Int32(r.Other), Counted: conv.Int32(r.Counted), RollMode: advantage.ModeKey(r.Mode), Auto: r.Auto, Lucky: r.Lucky, countedRoll: r.Roll,
		})
	}
	return out
}

// trapDamageInCombat records one damage part for a combatant: a player's
// character's waits for the master as a ROLLED pending damage; an NPC's or a
// creature's is APPLIED at once (who is updated with its new hit points, so the next
// part lands on them).
func (s *Service) trapDamageInCombat(ctx context.Context, c *combatTx, pointID string, who *playdb.Combatant, d traprolls.DamageRoll, hold bool) (trapDamageEvent, error) {
	status := pendingRolled
	var resolved *time.Time
	if hold { // a Feather Fall may take it away
		status = pendingAwaitingReaction
	} else if holdsHP(*who) {
		status, resolved = pendingApplied, &c.now
	}
	settled, err := s.settleDamage(ctx, c, *who, d.DamageType, conv.Int32(d.Amount))
	if err != nil {
		return trapDamageEvent{}, err
	}
	p, err := c.q.InsertTrapPendingDamage(ctx, playdb.InsertTrapPendingDamageParams{
		EncounterID: c.enc.ID, TargetID: who.ID, Status: status, Critical: d.Critical,
		DiceCount: clamp32(d.Count, 0, 100), DiceSides: clamp32(d.Sides, 0, 100), DiceBonus: clamp32(d.Bonus, -1000, 1000),
		DamageType: d.DamageType, Faces: faces32(d.Faces), Amount: &settled.amount, RollTotal: new(conv.Int32(d.RollTotal)), Half: d.Half,
		CreatedAt: c.now, ResolvedAt: resolved, TrapPointID: &pointID, CriticalMax: clamp32(d.CriticalMax, 0, 10000), CriticalMaxRule: d.MaxRule,
	})
	if err != nil {
		return trapDamageEvent{}, fmt.Errorf("open the trap's damage: %w", err)
	}
	var hit damageHit
	if hold {
		hit = damageHit{Pending: p.ID, Target: who.ID, Amount: settled.amount, Half: p.Half, Shown: settled.shown()}
		if err := keepSteps(ctx, c, p.ID, settled); err != nil {
			return trapDamageEvent{}, err
		}
	} else if hit, _, err = s.landSettled(ctx, c, p, who, settled); err != nil { // only an NPC or a creature takes it now
		return trapDamageEvent{}, err
	}
	if hit.Applied && hit.After != nil {
		who.HpCurrent, who.HpTemp, who.Defeated = &hit.After.HP, &hit.After.Temp, hit.After.Defeated
	}
	de := trapDamageEventOf(d)
	de.damageHit = hit
	return de, nil
}

// trapDamageEventOf is a damage roll as the event keeps it: the dice and what they rolled, not
// where the damage went.
func trapDamageEventOf(d traprolls.DamageRoll) trapDamageEvent {
	return trapDamageEvent{
		Type: d.DamageType, DiceCount: clamp32(d.Count, 0, 100), DiceSides: clamp32(d.Sides, 0, 100), Bonus: clamp32(d.Bonus, -1000, 1000),
		Faces: faces32(d.Faces), RollTotal: conv.Int32(d.RollTotal), Critical: d.Critical, CriticalMax: clamp32(d.CriticalMax, 0, 10000), MaxRule: d.MaxRule,
	}
}

// inArea lists the combatants with a square of their space in the area: placed, not defeated.
func inArea(cs []playdb.Combatant, area maplink.Trap) []playdb.Combatant {
	var out []playdb.Combatant
	for _, c := range cs {
		if placed(c) && !c.Defeated && !c.Dismissed && spaceOf(cs, c).Any(area.Covers) {
			out = append(out, c)
		}
	}
	return out
}

// trapModesOf works out the modes of a trap's attack at a combatant and of its saving
// throw (SRD 5.1): the combatant's conditions and states count, and so does Danger
// Sense, but only against a trap the character knew before it fired: a hidden trap
// is no effect it sees, and the source is not even named (RN-10).
func (s *Service) trapModesOf(ctx context.Context, tx pgx.Tx, campaignID string, trap maplink.Trap, c playdb.Combatant, sun sunReading, states map[string][]playdb.CombatantState, ability string, against []string, out *trapTarget) error {
	sheet, err := s.sheetOf(ctx, tx, campaignID, c)
	if err != nil {
		return err
	}
	creature, _, err := s.saveCreature(ctx, tx, campaignID, c, sun, states, sheet.Traits)
	if err != nil {
		return err
	}
	out.Facts, out.Hide = creature, hiddenToRoller(states, c, nil)
	attack := combat.AttackMode(combat.AttackScene{Target: creature, Ranged: true, AttackerNeedsNoSight: true}) // a trap relies on no sight
	out.AttackSources = attack.Sources
	out.AttackMode = combat.Resolve(attack.Sources)
	out.Later = traprolls.AfterFirst(creature)
	if ability != "" {
		sources := combat.SaveMode(combat.SaveScene{Creature: creature, Ability: ability, EffectVisible: trap.Knows(c.CharacterID), Against: against})
		out.SaveSources, out.SaveMode = sources, combat.Resolve(sources)
		out.SaveAuto = combat.AutoFailsSave(creature, ability)
		out.Lucky = luckySaver(c, sheet.Traits) // a halfling player's 1 is rolled again by the app (combat_lucky.go)
		out.SaveFloor = floors.For(sheet.Traits, rules.RollAppliesSave, false)
		out.SaveDice = effectDiceFor(states, c.ID, rules.RollAppliesSave)
		for i := range out.SaveDice {
			out.SaveDice[i].CharacterID = c.CharacterID
		}
	}
	return nil
}
