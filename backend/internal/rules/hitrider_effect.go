package rules

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The lasting effect of a hit_rider (`hit_effect`): what a hit leaves on its target instead of moving it. Its
// conditions and modifiers are checked as a feature's lasting effect is, and the compiled content keeps one EffectDef
// for each such rider under the rider's key.

// When the effect of a hit_rider ends (its `lasts`): at the next turn of its holder, the attacker.
const (
	HitLastsStartOfHolderTurn = "start_of_holder_turn"
	HitLastsEndOfHolderTurn   = "end_of_holder_turn"
)

// maxHitEffectRounds is the most `duration_rounds` of a hit_rider.
const maxHitEffectRounds = 100

var hitLastsDurations = map[string]string{
	HitLastsStartOfHolderTurn: EffectDurationUntilStartOfTurnOf,
	HitLastsEndOfHolderTurn:   EffectDurationUntilEndOfTurnOf,
}

var hitLasts = []string{HitLastsStartOfHolderTurn, HitLastsEndOfHolderTurn}

var hitLastsNms = map[string]string{
	HitLastsStartOfHolderTurn: "Até o começo do seu próximo turno",
	HitLastsEndOfHolderTurn:   "Até o fim do seu próximo turno",
}

func hitLastsValues() []MenuValue {
	return namedMenu(hitLasts, func(k string) string { return hitLastsNms[k] })
}

// hitRiderWhat names the field wrong in what the hit does: one push or pull, or one lasting effect with its end.
func hitRiderWhat(e *Effect) (field, msg string) {
	switch {
	case e.HitEffect == nil:
		return hitMoveShape(e)
	case e.ForcedMove != "":
		return "hit_effect", "a hit_rider offers one thing: a forced_move or a hit_effect, each in a hit_rider of its own"
	case e.ForcedMoveFt != 0:
		return "forced_move_ft", "forced_move_ft is of a forced_move"
	}
	return hitEndShape(e)
}

// hitMoveShape names the field wrong in a hit_rider that moves its target.
func hitMoveShape(e *Effect) (field, msg string) {
	switch {
	case !slices.Contains(forcedMoves, e.ForcedMove):
		return "forced_move", fmt.Sprintf("forced_move %q is not push or pull, and there is no hit_effect", e.ForcedMove)
	case e.ForcedMoveFt < feetStep || e.ForcedMoveFt > MaxForcedMoveFt || e.ForcedMoveFt%feetStep != 0:
		return "forced_move_ft", fmt.Sprintf("forced_move_ft %d is not %d to %d in steps of %d", e.ForcedMoveFt, feetStep, MaxForcedMoveFt, feetStep)
	case e.Lasts != "":
		return "lasts", "lasts is of a hit_effect"
	case e.DurationRounds != "":
		return "duration_rounds", "duration_rounds is of a hit_effect"
	}
	return "", ""
}

// hitEndShape names the field wrong in how long a hit_effect lasts: `lasts` or a whole number of rounds.
func hitEndShape(e *Effect) (field, msg string) {
	switch {
	case (e.Lasts == "") == (e.DurationRounds == ""):
		return "lasts", "a hit_effect takes one of lasts and duration_rounds"
	case e.Lasts != "" && !slices.Contains(hitLasts, e.Lasts):
		return "lasts", fmt.Sprintf("lasts %q is not start_of_holder_turn or end_of_holder_turn", e.Lasts)
	case e.DurationRounds != "" && hitRounds(e.DurationRounds) == 0:
		return "duration_rounds", fmt.Sprintf("duration_rounds %q is not a whole number from 1 to %d", e.DurationRounds, maxHitEffectRounds)
	}
	return "", ""
}

// hitRounds is the duration_rounds of a hit_rider, 0 when it is not a plain whole number from 1 to 100.
func hitRounds(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > maxHitEffectRounds || strconv.Itoa(n) != s {
		return 0
	}
	return n
}

// checkHitEffect checks the lasting effect of a table's hit_rider, at the fields under `hit_effect`. What is its own
// is checked here: no applies (the rider's saving throw decides) and no aura; except_source is allowed on
// attack_disadvantage. The rest goes through the checks of a feature's lasting effect.
func (b *overlayBuilder) checkHitEffect(site effectSite, e *Effect) error {
	var c entryErrors
	at := func(attr, msg string) { c.at(site.owner, site.path, ".hit_effect"+attr, ReasonValue, "%s", msg) }
	eff := *e.HitEffect
	if eff.Applies != "" {
		at(".applies", "a hit's effect has no applies: the rider's saving throw says who gets it")
	}
	if eff.Aura != nil {
		at(".aura", "a hit's effect is on its target: it is not an aura")
	}
	eff.Applies, eff.Aura, eff.Modifiers = "", nil, withoutSparedSource(eff.Modifiers)
	ts := &TableSpell{TableEntry: TableEntry{Key: site.owner}, Effect: &eff, Duration: TableDuration{Kind: DurationTimed}}
	var shared entryErrors
	b.checkLastingEffect(&shared, site.owner, site.path, ts, SpellTarget{Kind: TargetCreature}, true)
	for _, oe := range shared.list {
		oe.Field = strings.Replace(oe.Field, site.path+".effect", site.path+".hit_effect", 1)
		c.list = append(c.list, oe)
	}
	return c.err()
}

// withoutSparedSource is mods for the shared check, which refuses except_source: it is taken off the
// attack_disadvantage, the one kind that reads it.
func withoutSparedSource(mods []EffectModifier) []EffectModifier {
	out := slices.Clone(mods)
	for i := range out {
		if out[i].Kind == ModifierAttackDisadvantage {
			out[i].ExceptSource = false
		}
	}
	return out
}

// keepHitEffects registers the EffectDef of every hit_rider with a hit_effect, under the rider's key, and refuses
// one whose key the effect of the feature's own use already has.
func (b *overlayBuilder) keepHitEffects() error {
	if err := b.checkHitEffectKeys(); err != nil {
		return err
	}
	for owner, effects := range b.n.effects {
		nth := 0
		for _, e := range effects {
			if e.Type != "hit_rider" {
				continue
			}
			nth++
			if e.HitEffect != nil {
				key := HitRiderKey(owner, nth)
				b.n.riderEffects[key] = hitEffectDef(key, b.n.namePT(owner), e)
			}
		}
	}
	return nil
}

// checkHitEffectKeys refuses a hit_effect in the first hit_rider of a feature whose use puts an effect: both would
// be kept under the feature's key.
func (b *overlayBuilder) checkHitEffectKeys() error {
	var c entryErrors
	for _, p := range b.pending {
		if !slices.ContainsFunc(p.effects, hasUseEffect) {
			continue
		}
		i := slices.IndexFunc(p.effects, func(e Effect) bool { return e.Type == "hit_rider" })
		if i >= 0 && p.effects[i].HitEffect != nil {
			c.at(p.owner, fmt.Sprintf("%s.effects[%d]", p.path, i), ".hit_effect", ReasonValue,
				"the feature's use already puts an effect under this rider's key: put the hit_effect in another feature, or after a push or a pull")
		}
	}
	return c.err()
}

func hasUseEffect(e Effect) bool {
	return e.Use != nil && e.Use.Applies != nil && e.Use.Applies.Effect != nil
}

// hitEffectDef is the hit_effect of e as the combat reads an effect, with the clock anchored on the attacker.
func hitEffectDef(key, namePT string, e *Effect) *EffectDef {
	d := tableEffectDef(&TableSpell{TableEntry: TableEntry{Key: key, NamePT: namePT}, Effect: e.HitEffect})
	d.Kind = "feature"
	d.Duration = &EffectDuration{Kind: hitLastsDurations[e.Lasts], Anchor: EffectAnchorCaster}
	if n := hitRounds(e.DurationRounds); n > 0 {
		d.Duration.Kind, d.Duration.Rounds = EffectDurationRounds, n
	}
	return d
}
