package play

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/play/apiwords"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dice"
	"github.com/PuraFome/meuRPG/backend/internal/play/advantage"
	"github.com/PuraFome/meuRPG/backend/internal/play/beside"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
	"github.com/PuraFome/meuRPG/backend/internal/play/coverwire"
	"github.com/PuraFome/meuRPG/backend/internal/play/distance"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/mirror"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/reach"
	"github.com/PuraFome/meuRPG/backend/internal/play/rollbonus"
	"github.com/PuraFome/meuRPG/backend/internal/play/sight"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// Advantage and disadvantage on the d20 rolls of a combat (SRD 5.1, "Advantage
// and Disadvantage"). The rules are package combat's (AttackMode, SaveMode); this
// file reads the combat for the facts they need (conditions, states, squares,
// sides, who sees whom), keeps the whole truth apart from what a viewer may read
// (RN-10, RN-20: a circumstance that rests on something the master hides counts in
// the mode and is never named), and writes the sentence of each source.

// The state kinds of combatant_states.
const (
	stateRage     = apiwords.StateRage
	stateMark     = apiwords.StateMark
	stateDodging  = apiwords.StateDodging
	stateReckless = apiwords.StateReckless
)

// statesOf groups the states of a combat by the combatant that has them.
func statesOf(states []playdb.CombatantState) map[string][]playdb.CombatantState {
	out := map[string][]playdb.CombatantState{}
	for _, st := range states {
		out[st.CombatantID] = append(out[st.CombatantID], st)
	}
	return out
}

// hasState says whether the combatant is in a state of the kind.
func hasState(states map[string][]playdb.CombatantState, id, kind string) bool {
	return slices.ContainsFunc(states[id], func(s playdb.CombatantState) bool { return s.Kind == kind })
}

// creatureFacts is what the advantage rules read about a combatant. A rage whose
// benefits hold needs the sheet's armor (heavy armor cancels them): traits are the
// sheet's, or the zero value when the caller has no sheet at hand.
func creatureFacts(c playdb.Combatant, states map[string][]playdb.CombatantState, traits link.Traits) combat.Creature {
	attackDisadvantage, spares := effectAttackDisadvantage(states, c.ID)
	return combat.Creature{
		ID:              c.ID,
		Squeezed:        squeezes(c),
		Conditions:      c.Conditions,
		Dodging:         hasState(states, c.ID, stateDodging),
		Reckless:        hasState(states, c.ID, stateReckless),
		PackTactics:     traits.PackTactics,
		MagicResistance: traits.MagicResistance,
		// The sun itself (Sunlit) is the combat's fact, set where the combat is read; the traits are the sheet's.
		SunlightSensitivity: traits.SunlightSensitivity, SunlightWeakness: traits.SunlightWeakness,
		Evasion:     traits.Evasion,
		DangerSense: traits.DangerSense,
		Raging:      hasState(states, c.ID, stateRage) && !traits.HeavyArmor,
		// The effects that last (RN-22): exhaustion, Faerie Fire's outline, the advantage on saving
		// throws an effect gives and the disadvantage one gives the creature's attack rolls.
		Exhaustion: int(c.ExhaustionLevel), Outlined: hasEffect(states, c.ID, "spell:faerie-fire"), SaveAdvantage: effectSaveAdvantage(states, c.ID), CheckAdvantage: effectCheckAdvantage(states, c.ID),
		AttackDisadvantage: attackDisadvantage, AttackDisadvantageSpares: spares, AttackAdvantage: effectAttackAdvantage(states, c.ID),
		AttackedDisadvantage: effectAttackedDisadvantage(states, c.ID),
		AttackedAdvantage:    effectAttackedAdvantage(states, c.ID),
		Type:                 traits.CreatureType,
		Wards:                effectWards(states, c.ID),
		SaveDisadvantage:     abilitiesOfKind(states, c.ID, rules.ModifierSaveDisadvantage),
		CheckDisadvantage:    abilitiesOfKind(states, c.ID, rules.ModifierCheckDisadvantage),
		ArmorUntrained:       traits.ArmorUntrained,
		TaggedSaves:          advantage.TaggedSaves(traits.TaggedSaves),
		// A table feature's flag: only the save that keeps a concentration reads it.
		ConcentrationAdvantage: traits.HasFlag(rules.FlagConcentrationAdvantage),
	}
}

// saveCreature is what a saving throw reads about a combatant: its facts, the combat's sunlight and
// the down fact (advantage.Down), and says whether the combatant is down. tx is nil for a read through the pool.
func (s *Service) saveCreature(ctx context.Context, tx pgx.Tx, campaignID string, c playdb.Combatant, sunlit sunReading, states map[string][]playdb.CombatantState, traits link.Traits) (combat.Creature, bool, error) {
	sun, err := sunlit()
	if err != nil {
		return combat.Creature{}, false, err
	}
	down, err := s.isDown(ctx, tx, campaignID, c)
	if err != nil {
		return combat.Creature{}, false, err
	}
	return advantage.Down(sun.facts(creatureFacts(c, states, traits), c), down), down, nil
}

// fighting says the combatant is in the fight (not defeated, not dismissed) and
// can act: it is not incapacitated.
func fighting(c playdb.Combatant) bool {
	return !c.Defeated && !c.Dismissed && !slices.ContainsFunc(incapacitating, func(k string) bool { return slices.Contains(c.Conditions, k) })
}

// attackShape is what an attack is, for the rules of "Ranged Attacks".
type attackShape struct {
	// Melee says a melee attack (a thrown weapon is one too, until it is thrown).
	Melee bool
	// Weapon says a weapon attack (an unarmed strike too), not a spell.
	Weapon bool
	// UsesStrength says it is made with Strength.
	UsesStrength bool
	// Ability is the ability the attack uses ("str", "dex"...), "" for a spell attack.
	Ability string
	// RangeFt is the reach or the normal range, LongRangeFt the long range.
	RangeFt, LongRangeFt int
	// Thrown says a melee weapon that has a throwing range.
	Thrown bool
	// MeleeReachFt is how far it is a melee attack: up to there a thrown weapon is not
	// thrown (5 ft, or the longer reach a weapon rule gives it).
	MeleeReachFt int
	// farFt is the distance taken for this target in a combat without a map, 0 for none.
	farFt int32
}

// rangedAt says the attack is made at range: a ranged one, or a thrown weapon used on
// a target beyond its melee reach (SRD 5.1, "Ranged Attacks"). known says there is a distance, the
// squares' or the one taken without a map: without it a thrown weapon is in melee.
func (s attackShape) rangedAt(dist int32, known bool) bool {
	return !s.Melee || (s.Thrown && known && dist > conv.Int32(s.MeleeReachFt))
}

// physical says the attack is made with Strength or Dexterity.
func (s attackShape) physical() bool { return combat.ArmorSpoilsAbility(s.Ability) }

// shapeOfAttack reads a sheet's attack. A spell line is melee or ranged as its spell attack says (a stat block's melee
// line too); one that does not say is ranged when its range is beyond touch.
func shapeOfAttack(a link.Attack) attackShape {
	shape := attackShape{
		Melee: a.Melee, Weapon: a.Weapon || (!a.Spell && !a.Save), UsesStrength: a.Ability == "str", Ability: a.Ability,
		RangeFt: a.RangeFt, LongRangeFt: a.LongRangeFt, MeleeReachFt: reach.AttackMelee(a),
	}
	switch {
	case a.Spell:
		shape.Melee = a.Melee || a.SpellAttackType == "melee" || (a.SpellAttackType == "" && a.RangeFt <= meleeReachFt)
		shape.Weapon = false
	case a.Melee && a.LongRangeFt > shape.MeleeReachFt:
		shape.Thrown = true
	}
	if shape.Melee && !shape.Thrown {
		shape.RangeFt = max(shape.RangeFt, shape.MeleeReachFt)
	}
	return shape
}

// shapeOfSpell reads a spell's attack roll: melee when it is a touch, else ranged
// with the spell's range (a Self spell, its reach).
func shapeOfSpell(sp link.Spell) attackShape {
	return attackShape{Melee: sp.AttackType == "melee", RangeFt: max(sp.RangeFt, sp.ReachFt)}
}

// modeFacts is the combat as the advantage rules read it.
type modeFacts struct {
	cs      []playdb.Combatant
	states  map[string][]playdb.CombatantState
	theatre bool
	// hiding are the creatures hidden from others and the helps that hold (combat_hide.go,
	// combat_help.go): a creature that has not noticed its hider cannot see it, and the
	// attack of the creature an ally helped has advantage.
	hiding []playdb.CombatHiding
	helps  []playdb.CombatHelp
	// sight is the fog of the combat's map, nil without one.
	sight *fogSight
	// enc and surprised are the combat and who is surprised now, for the ambush effects.
	enc       playdb.Encounter
	surprised []string
	// down are the player's characters at 0 hit points: unconscious for an attack against them.
	down []string
	// seen is what the attacker and the target of one attack perceive of each other (perceiving), and foes the same for
	// the attacker and the enemies beside it, by the enemy's ID (withFoes). unread has both read as expectedSight does.
	seen   sight.Pair
	foes   map[string]sight.Pair
	unread bool
	// fright is what the attacker sees of what it fears, and fear how the rules read it for this reader.
	fright fright
	fear   combat.Fear
	// sun is the combat's sunlight, off by default (Sunlight Sensitivity and Weakness).
	sun sunlight
	// beside is who stands beside whom in a combat without a map: within 5 ft there.
	beside beside.State
	// unmarked leaves the master's mark out, for the mode without it.
	unmarked bool
}

// modeResult is the mode of one roll: the truth, and what a viewer may read.
type modeResult struct {
	// Mode is the mode the roll has; Sources the circumstances behind it.
	Mode    combat.RollMode
	Sources []combat.Source
	// Shown are the sources the viewer may read, written in Portuguese. A source
	// on something the viewer does not see is in Mode, left out or "Outra fonte".
	Shown []*playv1.AdvantageSource
	// CriticalOnHit says a hit is a critical hit by the target's condition.
	CriticalOnHit bool
	// Hide says which of Sources the viewer reads as "Outra fonte" (RN-10); nil when they read them all.
	Hide func(combat.Source) bool
	// read and notes write Shown: the circumstances, then the bonus lines.
	read  advantage.Reading
	notes []*playv1.AdvantageSource
	// marked says the master hid the attacker; unmarked are then the circumstances without the mark.
	marked   bool
	unmarked []combat.Source
}

// without is the mode the roll would have if the master had not hidden the attacker, false when the mark changes
// nothing in it.
func (m modeResult) without() (combat.RollMode, bool) {
	mode := combat.Resolve(m.unmarked)
	return mode, m.marked && mode != m.Mode
}

// add is the mode with one more circumstance, which the viewer knows: the list is written again.
func (m modeResult) add(src combat.Source) modeResult {
	m.Sources = append(slices.Clone(m.Sources), src)
	m.Mode = combat.Resolve(m.Sources)
	m.read = m.read.With(src)
	m.unmarked = append(slices.Clone(m.unmarked), src)
	m.Shown = append(m.read.List(), m.notes...)
	return m
}

// byMark names the unseen attacker after the master's mark, when the mark alone keeps it unseen.
func (m modeResult) byMark(sources []combat.Source) []combat.Source {
	if !m.marked {
		return sources
	}
	return advantage.ByMark(sources, m.unmarked)
}

// attackMode works out the mode of an attack roll. v is the viewer who reads the
// sources: facts it does not see count in the mode, left out or "Outra fonte".
func (f modeFacts) attackMode(attacker, target playdb.Combatant, attackerTraits link.Traits, shape attackShape, ownTurn bool, v combatViewer, names func(string) string) modeResult {
	f.fear = f.fright.fact(v.sees)
	truth := f.scene(attacker, target, attackerTraits, shape, ownTurn, nil)
	out := modeResult{Mode: combat.Resolve(combat.AttackMode(truth).Sources), Sources: combat.AttackMode(truth).Sources, CriticalOnHit: combat.AttackMode(truth).CriticalOnHit}
	if out.marked = attacker.Hidden; out.marked {
		g := f
		g.unmarked = true
		out.unmarked = combat.AttackMode(g.scene(attacker, target, attackerTraits, shape, ownTurn, nil)).Sources
	}
	seen := f.scene(attacker, target, attackerTraits, shape, ownTurn, &v)
	known := out.byMark(combat.AttackMode(seen).Sources)
	out.Sources = out.byMark(out.Sources)
	// As the viewer would expect it, with nobody's senses and no creature's type known.
	f.seen, f.unread = expectedSight(f.seen, attacker, target), true
	untyped := attackerTraits
	untyped.CreatureType = ""
	expected := out.byMark(combat.AttackMode(f.scene(attacker, target, untyped, shape, ownTurn, &v)).Sources)
	// The viewer reads their own side's facts and the public ones; the critical hit
	// of a paralyzed or unconscious target is a condition they see on a target they
	// picked.
	self := v.master || v.owns(attacker)
	ctx := advantage.TextContext{Self: self, Names: names, Attacker: attacker.Label, Target: target.Label, AllyLabel: f.allyLabelNear(attacker, target, &v)}
	if h := f.helperOf(attacker, target); h != nil && (self || v.sees(*h)) {
		ctx.Helper = h.Label
	}
	// What an effect the master hides gives is "Outra fonte" to a player (RN-10).
	hide := v.hidesSource(f.states, attacker, target)
	if !v.readsBesideOfAll() { // and so is what a creature they do not see gives from beside
		known, hide = advantage.UnnamedBeside(out.Sources, known, hide)
	}
	out.Hide = hide
	out.read = advantage.Reading{Expected: expected, Known: known, Master: v.readsSenses(), Ctx: ctx, Hide: hide}
	out.notes = rollbonus.Sources(rollBonusesOf(f.states, attacker.ID, rules.RollAppliesAttack, ""), names, v.master, true)
	out.Shown = append(out.read.List(), out.notes...)
	return out
}

// scene fills the rules' AttackScene. view is the viewer whose sight limits the
// facts that rest on other creatures (an enemy near the attacker, an ally near the
// target); nil is the whole truth.
func (f modeFacts) scene(attacker, target playdb.Combatant, traits link.Traits, shape attackShape, ownTurn bool, view *combatViewer) combat.AttackScene {
	pool := f.cs
	if view != nil {
		pool = coverPool(f.cs, *view)
	}
	f, dist, known := f.between(pool, attacker, target, shape)
	ranged := shape.rangedAt(dist, known)
	reach, long := shape.RangeFt, shape.LongRangeFt
	if shape.Thrown && !ranged {
		reach, long = shape.MeleeReachFt, 0
	}
	s := combat.AttackScene{
		Attacker: f.sun.facts(creatureFacts(attacker, f.states, traits), attacker), Target: f.sun.facts(creatureFacts(target, f.states, link.Traits{}), target),
		AttackerNeedsNoSight: f.seen.AttackerNeedsNoSight,
		Ranged:               ranged, StrengthMelee: shape.Weapon && shape.Melee && !ranged && shape.UsesStrength, OwnTurn: ownTurn,
		DistanceKnown: known, DistanceFt: int(dist), ReachFt: reach, LongRangeFt: long,
		// A table feat's ranged_attack effect: the weapon keeps its aim at long range.
		NoLongRangeDisadvantage:   shape.Weapon && traits.RangedWeaponNoLongRangeDisadvantage,
		StrengthOrDexterityWeapon: shape.Weapon && shape.physical(),
	}
	s.Attacker.Fear = f.fear
	s.Attacker.Perceived, s.Target.Perceived = f.seen.AttackerPerceived, f.seen.TargetPerceived
	s.Target = advantage.Down(s.Target, slices.Contains(f.down, target.ID))
	s.Helped = f.helperOf(attacker, target) != nil
	s.AttackerUnseen, s.TargetUnseen = f.unseenSides(attacker, target)
	f.standingNear(&s, attacker, target, traits, shape, view)
	f.ambush(&s, target, traits)
	return s
}

// standingNear fills what the scene says of who stands near: an ally of the attacker beside the target
// (Pack Tactics), and an enemy beside an attacker who shoots. It reads s.Ranged and s.DistanceKnown.
func (f modeFacts) standingNear(s *combat.AttackScene, attacker, target playdb.Combatant, traits link.Traits, shape attackShape, view *combatViewer) {
	placed := s.DistanceKnown || f.theatre
	s.AllyNearTarget = placed && traits.PackTactics && f.allyOf(attacker, target, view) != nil
	s.HostileNearAttacker = placed && s.Ranged && !ignoresHostileNearby(shape, traits) && f.hostileNear(attacker, view)
}

// between is the distance of the scene and the facts it is read with: the squares on a map, and without
// one the distance taken, which also says whether the two are beside each other for this roll.
func (f modeFacts) between(pool []playdb.Combatant, attacker, target playdb.Combatant, shape attackShape) (modeFacts, int32, bool) {
	if !f.theatre {
		dist, known := distanceFt(pool, attacker, target)
		return f, dist, known
	}
	stored, ft, known := distance.Between(f.beside, attacker.ID, target.ID, shape.farFt)
	f.beside = stored
	return f, ft, known
}

// ignoresHostileNearby says a table feature's ignore_hostile_nearby flag lifts the disadvantage of
// a ranged weapon attack (not a spell's).
func ignoresHostileNearby(shape attackShape, traits link.Traits) bool {
	return shape.Weapon && traits.HasFlag(rules.FlagIgnoreHostileNearby)
}

// ambush fills what the attacker's ambush effects ask of the target: that it has not had its
// turn yet (advantage) and that it is surprised (a hit is critical).
func (f modeFacts) ambush(s *combat.AttackScene, target playdb.Combatant, traits link.Traits) {
	if traits.UnactedAdvantage != "" && combat.HasNotActed(f.enc.Status == statusActive, int(f.enc.Round), currentOrder(f.enc, f.cs), int(target.OrderIndex)) {
		s.UnactedAdvantage = traits.UnactedAdvantage
	}
	s.SurprisedCritical = traits.SurprisedCritical != "" && slices.Contains(f.surprised, target.ID)
}

// unseen says the observer has not noticed its hider, or a fog map hides the NPC from the observer's player. The
// master's "hidden" mark is not read here: it counts for the attacker alone (markedFrom). What a creature does not see with its own senses is in the pair of the attack (lostTo).
func (f modeFacts) unseen(observer, subject playdb.Combatant) bool {
	if slices.ContainsFunc(f.hiding, func(h playdb.CombatHiding) bool {
		return h.HiderID == subject.ID && h.ObserverID == observer.ID && !h.Noticed
	}) {
		return true // a hider the observer has not noticed (SRD 5.1, "Hiding")
	}
	if subject.Kind != kindNPC || subject.Side == observer.Side {
		return false
	}
	if f.playersSight(observer, subject) {
		return !f.sight.seesNPC(*observer.UserID, f.cs, subject)
	}
	return false
}

// helperOf is the combatant whose Help holds for the attacker against the target: the
// Help of an ally aimed at that target, not used and not past its helper's next turn.
func (f modeFacts) helperOf(attacker, target playdb.Combatant) *playdb.Combatant {
	for _, h := range f.helps {
		if h.Kind != contestrule.HelpAttack || !helpsAlly(h, attacker) || conv.OrZero(h.TargetID) != target.ID {
			continue
		}
		if helper, ok := helpHelper(f.cs, h); ok {
			return &helper
		}
	}
	return nil
}

// near says the two are within 5 ft of each other: by their squares, or beside each other without a map.
func (f modeFacts) near(pool []playdb.Combatant, a, b playdb.Combatant) bool {
	if f.theatre {
		return f.beside.Has(a.ID, b.ID)
	}
	d, ok := distanceFt(pool, a, b)
	return ok && d <= meleeReachFt
}

// allyOf is an ally of the attacker, not incapacitated, within 5 ft of the target
// (Pack Tactics). With a view, only an ally the viewer sees counts.
func (f modeFacts) allyOf(attacker, target playdb.Combatant, view *combatViewer) *playdb.Combatant {
	pool := f.cs
	if view != nil {
		pool = coverPool(f.cs, *view)
	}
	for i := range f.cs {
		c := f.cs[i]
		if c.ID == attacker.ID || c.ID == target.ID || c.Side != attacker.Side || !fighting(c) || (view != nil && !view.sees(c)) {
			continue
		}
		if f.near(pool, c, target) {
			return &f.cs[i]
		}
	}
	return nil
}

func (f modeFacts) allyLabelNear(attacker, target playdb.Combatant, view *combatViewer) string {
	if c := f.allyOf(attacker, target, view); c != nil {
		return c.Label
	}
	return ""
}

// hostileNear says a hostile creature that can see the attacker and is not
// incapacitated stands within 5 ft of it (SRD, "Ranged Attacks"; seesShooter). With a view,
// only a creature the viewer sees counts.
func (f modeFacts) hostileNear(attacker playdb.Combatant, view *combatViewer) bool {
	pool := f.cs
	if view != nil {
		pool = coverPool(f.cs, *view)
	}
	return slices.ContainsFunc(f.cs, func(c playdb.Combatant) bool {
		return f.foe(attacker, c) && f.near(pool, c, attacker) && (view == nil || view.sees(c)) && f.seesShooter(c, attacker)
	})
}

// ---- reading the combat ----

// readStates reads the states of the combat.
func (s *Service) readStates(ctx context.Context, tx pgx.Tx, encID string) (map[string][]playdb.CombatantState, error) {
	rows, err := s.queriesIn(tx).ListCombatantStates(ctx, encID)
	if err != nil {
		return nil, fmt.Errorf("list the states: %w", err)
	}
	return statesOf(rows), nil
}

// d20Roll is a d20 roll with the mode: the faces rolled, the die that counts and the
// total.
type d20Roll struct {
	// Faces are the d20 rolled or typed: one, or two with advantage or disadvantage.
	Faces []int
	// Index is the die that counts.
	Index int
	// Total is the number the die counts as plus the modifier.
	Total    int
	Physical bool
	// CountedValue is the number a floor made the die that counts count as.
	// It is 0 when the die counts as it came up.
	// It is a number, unlike the Index of a pair.
	CountedValue int
	// CountedBy is the content key of the feature that gave the floor.
	CountedBy string
}

// Face is the die that counts as it came up: what the roll shows.
func (r d20Roll) Face() int { return r.Faces[r.Index] }

// Value is the number the die that counts counts as: the face, or the floor that raised it.
// Every rule that reads the die reads this one.
func (r d20Roll) Value() int {
	if r.CountedValue > 0 {
		return r.CountedValue
	}
	return r.Face()
}

// otherFace is the die that does not count, 0 when there was only one.
func (r d20Roll) otherFace() int {
	if len(r.Faces) < pairDice {
		return 0
	}
	return r.Faces[1-r.Index]
}

// invalidArgument makes the refusal of a check on a request's plain values the API's.
func invalidArgument[T any](v T, err error) (T, error) {
	if err != nil {
		err = connect.NewError(connect.CodeInvalidArgument, err)
	}
	return v, err
}

// d20With rolls the d20 of a roll with the mode: one die, or two with advantage or
// disadvantage (SRD 5.1). In the app the server rolls them; with physical dice the
// player typed as many faces as the mode needs, and a different number is refused.
// The die that counts is the higher with advantage and the lower with disadvantage.
func (s *Service) d20With(in rollInput, modifier int, mode combat.RollMode) (d20Roll, error) {
	n := mode.Dice()
	var faces []int
	switch {
	case in.inApp:
		res, err := dice.Roll(s.roller, dice.Expr{Count: n, Sides: d20Sides})
		if err != nil {
			return d20Roll{}, fmt.Errorf("roll the d20: %w", err)
		}
		faces = res.Faces
	case len(in.typedFaces) > 0:
		faces = in.typedFaces
	default:
		faces = []int{in.typed}
	}
	at := ""
	if in.ray > 0 { // the entry of ray_rolls the faces were typed in
		at = fmt.Sprintf("ray_rolls[%d]: ", in.ray-1)
	}
	if len(faces) != n {
		return d20Roll{}, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("%sthe roll takes %d d20: type %d face(s) in d20_faces", at, n, n))
	}
	for _, f := range faces {
		if f < 1 || f > 20 {
			return d20Roll{}, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("%sd20_face must be 1 to 20", at))
		}
	}
	idx := mode.Pick(faces)
	return d20Roll{Faces: faces, Index: idx, Total: faces[idx] + modifier, Physical: !in.inApp}, nil
}

// d20Faces are the dice of a stored d20 roll in the order they were rolled.
func (ev actionEvent) d20Faces() []int32 {
	if ev.D20B == 0 {
		return []int32{ev.D20}
	}
	return pairOf(ev.D20, ev.D20B, ev.Counted)
}

// d20Proto is the d20 of an attack event as a DiceRoll, with the die Lucky rolled again.
func d20Proto(ev actionEvent) *playv1.DiceRoll {
	roll := diceRoll(clamp32(len(ev.d20Faces()), 1, 2), 20, ev.d20Faces(), ev.Modifier, ev.Total, ev.Physical)
	roll.CountedIndex = ev.Counted
	roll.Rerolled = strokeRerolls(ev.Lucky, ev.Stroke)
	return ev.Mark(roll)
}

// turnModes is what GetTurnOptions needs to write the mode of each attack against
// each target: the combatant's sheet and the combat as the rules read it.
type turnModes struct {
	who     playdb.Combatant
	sheet   link.Sheet
	facts   modeFacts
	viewer  combatViewer
	names   func(string) string
	ownTurn bool
	// pairs are what the combatant and each creature it is asked about perceive of each other.
	pairs *sight.Book[playdb.Combatant, sight.Pair]
}

// turnModes reads the combat for the modes of a combatant's attacks.
func (s *Service) turnModes(ctx context.Context, campaignID string, d *encounterData, sight *fogSight, v combatViewer, who playdb.Combatant) (turnModes, error) {
	sheet, err := s.sheetOf(ctx, nil, campaignID, who)
	if err != nil {
		return turnModes{}, err
	}
	states, err := s.readStatesAt(ctx, nil, d.enc.ID, &v)
	if err != nil {
		return turnModes{}, err
	}
	hiding, helps, err := s.contestFacts(ctx, s.queries, d.enc, d.cs)
	if err != nil {
		return turnModes{}, err
	}
	surprised, err := s.surprisedFacts(ctx, nil, campaignID, s.queries, d.enc, d.cs)
	if err != nil {
		return turnModes{}, err
	}
	down, err := s.downCharacters(ctx, nil, campaignID, d.cs)
	if err != nil {
		return turnModes{}, err
	}
	sun, err := s.sunlightOf(ctx, s.queries, d.enc, d.cs)
	if err != nil {
		return turnModes{}, err
	}
	see := eyes{hiding: hiding, states: statesOf(d.states), zones: d.zones, theatre: isTheatre(d.enc), board: boardOf(d.enc), fog: sight, all: d.cs}.hazed()
	pairs := s.pairsOf(ctx, nil, campaignID, see, who, sheet.Senses)
	t := turnModes{
		pairs: pairs, who: who, sheet: sheet, viewer: v, names: s.namesFor(ctx, campaignID), ownTurn: actsNow(d.enc, who),
		facts: modeFacts{fright: see.fright(who, sheet.Senses), cs: d.cs, states: states, theatre: isTheatre(d.enc), sight: sight, hiding: hiding, helps: helps, enc: d.enc, surprised: surprised, down: down, sun: sun, beside: d.beside},
	}
	t.facts = t.facts.withFoes(who, pairs)
	return t, pairs.Err
}

// annotate fills the mode, the sources and the critical hit of each target of an
// attack. The mode is the server's suggestion: the one RollAttack takes unless the
// caller changes it.
func (t turnModes) annotate(attackKey string, targets []*playv1.TargetInReach) []*playv1.AttackDistanceOption {
	i := slices.IndexFunc(t.sheet.Attacks, func(a link.Attack) bool { return a.Key == attackKey })
	if i < 0 {
		return t.annotateShape(nil, targets)
	}
	shape := shapeOfAttack(t.sheet.Attacks[i])
	return t.annotateShape(&shape, targets)
}

// dropIgnoredCover takes off an attack's targets the half and three-quarters cover the
// attacker's own feature ignores for it (a table feat's ranged_attack effect), as
// RollAttack does: a thrown weapon only on the targets it is thrown at, beyond its melee reach.
func (t turnModes) dropIgnoredCover(attackKey string, targets []*playv1.TargetInReach) {
	i := slices.IndexFunc(t.sheet.Attacks, func(a link.Attack) bool { return a.Key == attackKey })
	if i < 0 {
		return
	}
	shape := shapeOfAttack(t.sheet.Attacks[i])
	for _, tg := range targets {
		aimed := t.aimed(shape, tg.GetCombatantId())
		if ignoresCover(t.sheet.Traits, aimed, aimed.rangedAt(aimed.measured(tg.GetDistanceFt(), tg.DistanceFt != nil && !t.facts.theatre))) {
			coverwire.ClearPartial(tg)
		}
	}
}

// annotateShape is annotate for an attack of a known shape; a nil shape leaves the
// targets at the normal mode. A spell attack uses it with the shape CastSpell rolls
// with (shapeOfSpell), so the cast sheet's suggestion is the mode the cast takes. Without a map the mode is
// the one of nothing said, each target also has its entries, and the distances that may be said are returned.
func (t turnModes) annotateShape(shape *attackShape, targets []*playv1.TargetInReach) []*playv1.AttackDistanceOption {
	for _, tg := range targets {
		tg.RollMode = playv1.RollMode_ROLL_MODE_NORMAL
		tg.Beside = t.facts.beside.Has(t.who.ID, tg.GetCombatantId())
		if shape == nil {
			continue
		}
		j := slices.IndexFunc(t.facts.cs, func(c playdb.Combatant) bool { return c.ID == tg.GetCombatantId() })
		if j < 0 {
			continue
		}
		r := t.read(t.facts.cs[j], t.aimed(*shape, tg.GetCombatantId()))
		tg.RollMode, tg.Sources, tg.CriticalOnHit, tg.ModeWithoutMark = r.Mode, r.Sources, r.CriticalOnHit, r.Without
		tg.AtDistance = t.entries(t.facts.cs[j], *shape)
		t.annotateDuplicates(tg, t.facts.cs[j])
	}
	if shape == nil || !t.facts.theatre {
		return nil
	}
	return shape.far().Options(t.viewer.mayGoPast())
}

// read is how the attack rolls against the target, as the viewer may read it.
func (t turnModes) read(target playdb.Combatant, shape attackShape) distance.Reading {
	t.facts.seen = t.pairs.Of(target.ID, target)
	r := t.facts.attackMode(t.who, target, t.sheet.Traits, shape, t.ownTurn, t.viewer, t.names)
	read := distance.Reading{Mode: advantage.ModeToProto[r.Mode], Sources: r.Shown, CriticalOnHit: r.CriticalOnHit}
	if mode, ok := r.without(); ok && t.viewer.master {
		read.Without = advantage.ModeToProto[mode]
	}
	return read
}

// aimed is the attack on the target with nothing said of the distance.
func (t turnModes) aimed(shape attackShape, target string) attackShape {
	if t.facts.theatre && target != t.who.ID {
		shape.farFt = shape.far().Unsaid(t.facts.beside.Has(t.who.ID, target))
	}
	return shape
}

// entries are the target's at_distance, nil on a map and for the combatant itself.
func (t turnModes) entries(target playdb.Combatant, shape attackShape) []*playv1.TargetAtDistance {
	if !t.facts.theatre || target.ID == t.who.ID {
		return nil
	}
	return shape.far().Entries(t.viewer.mayGoPast(), t.facts.beside.Has(t.who.ID, target.ID), func(ft int32) distance.Reading {
		shape.farFt = ft
		return t.read(target, shape)
	})
}

// spellModes is what the d20 rolls of a cast need, and keeps the circumstances of each
// target's roll for the answer.
type spellModes struct {
	in attackModeInputs
	v  combatViewer
	// reader is who the sources shown are for: v, unless a held roll's answer is rendered for another.
	reader combatViewer
	ask    modeAsk
	names  func(string) string
	traits link.Traits
	// senses are the caster's, for who perceives whom in a spell attack.
	senses link.Senses
	// attack (one for each attack roll at the target, in order) and save are the circumstances by target, as the caller may read them.
	attack map[string][][]*playv1.AdvantageSource
	save   map[string][]*playv1.AdvantageSource
	// pre is the d20 of a spell attack settled before the cast spent anything, when the caster's
	// player held a Bardic Inspiration die (inspiration_held.go); nil otherwise.
	pre *spellAttackPre
	// spend and key are the request's spend_favor and its idempotency key as parsed (parseKey: the one every hold, event and prompt keeps); favor is what the Inspiration did to the cast's spell attack
	// (favor_spend.go), decided in the first of the two places that work the attack's mode out.
	spend bool
	key   string
	favor favorUse
	// aims are the distances taken by target in a combat without a map (takeAims).
	aims map[string]distance.Aim
}

// spellModes reads the combat for the d20 rolls of a cast.
func (s *Service) spellModes(ctx context.Context, c *combatTx, m authz.Membership, v combatViewer, cs []playdb.Combatant, caster playdb.Combatant, req *playv1.CastSpellRequest, key string) (*spellModes, error) {
	in, err := s.readModeInputs(ctx, c, cs, &v)
	if err != nil {
		return nil, err
	}
	names, err := s.namerFor(ctx, c.tx, m.CampaignID)
	if err != nil {
		return nil, err
	}
	sheet, err := s.sheetOf(ctx, c.tx, m.CampaignID, caster)
	if err != nil {
		return nil, err
	}
	reader := v
	if who, ok := heldCallerOf(ctx, m.CampaignID); ok {
		reader = c.viewer(who, cs)
	}
	return &spellModes{
		in: in, v: v, reader: reader, names: names, traits: sheet.Traits, senses: sheet.Senses, ask: modeAsk{want: req.GetRollMode(), reason: req.GetModeReason()},
		spend: req.GetSpendFavor(), key: key,
		attack: map[string][][]*playv1.AdvantageSource{}, save: map[string][]*playv1.AdvantageSource{},
	}, nil
}

// attach puts the circumstances of each roll in the answer to the cast. A retry of a
// cast the closure never ran for has none.
func (m *spellModes) attach(cast *playv1.SpellCast) {
	if m == nil || cast == nil {
		return
	}
	rays := maps.Clone(m.attack) // each ray takes the sources of its own roll, in the order they were made
	for _, t := range cast.GetTargets() {
		if of := rays[t.GetCombatantId()]; len(of) > 0 && t.GetAttackRoll() != nil {
			t.AttackSources, rays[t.GetCombatantId()] = of[0], of[1:]
		}
		if sources := m.save[t.GetCombatantId()]; len(sources) > 0 && t.GetSave().GetRoll() != nil {
			t.Save.Sources = sources
		}
	}
}

// The d20 and the pair of them a roll with advantage or disadvantage takes.
const pairDice = 2

// annotateDuplicates says, on a target of an attack, how many duplicates its Mirror Image has and from which d20 the attack
// goes to one, to a viewer who reads the effect and an attacker they can fool.
func (t turnModes) annotateDuplicates(tg *playv1.TargetInReach, target playdb.Combatant) {
	row, left := duplicatesRow(effectsOn(t.facts.states, target.ID))
	if left > 0 && t.viewer.readsEffect(row, target) && !sparedDuplicates(t.who, t.pairs.Of(target.ID, target)) {
		tg.Duplicates, tg.DuplicateFrom = conv.Int32(left), conv.Int32(mirror.Needed(left))
	}
}
