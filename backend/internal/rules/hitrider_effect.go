package rules

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The lasting effect of a hit_rider (`hit_effect`): what a hit leaves on its target instead of moving it. Its
// conditions and modifiers are checked as a feature's lasting effect is, and the compiled content keeps one EffectDef
// for each such rider under a key of its own (HitEffectKey), named as the feature.

// When the effect of a hit_rider ends (its `lasts`): at the next turn of its holder, the attacker.
const (
	HitLastsStartOfHolderTurn = "start_of_holder_turn"
	HitLastsEndOfHolderTurn   = "end_of_holder_turn"
)

// maxHitEffectRounds is the most `duration_rounds` of a hit_rider.
const maxHitEffectRounds = 100

// The most and the least, in feet, a hit's effect takes from the target's speed: as the SRD's Ray of Frost does.
const (
	maxHitSlowFt = 60
	minHitSlowFt = feetStep
)

// HitEffectKey is the key of the effect of the n-th hit_rider of a feature (from 1). It is never the feature's, which
// its aura and the effect of its own use have.
func HitEffectKey(owner string, n int) string {
	return owner + "#hit" + strconv.Itoa(n)
}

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
// is checked here: no applies (the rider's saving throw decides), no aura and no value from an ability, which only an
// aura works out; except_source is allowed on attack_disadvantage and speed_add may slow. The rest goes through the
// checks of a feature's lasting effect.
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
	for i, m := range eff.Modifiers {
		if m.ValueAbility != "" || m.ValueMin != 0 {
			at(fmt.Sprintf(".modifiers[%d].value_ability", i), "only an aura works out a bonus from an ability: a hit's effect takes a value")
		}
	}
	eff.Applies, eff.Aura, eff.Modifiers = "", nil, forSharedCheck(eff.Modifiers)
	ts := &TableSpell{TableEntry: TableEntry{Key: site.owner}, Effect: &eff, Duration: TableDuration{Kind: DurationTimed}}
	var shared entryErrors
	b.checkLastingEffect(&shared, site.owner, site.path, ts, SpellTarget{Kind: TargetCreature}, true)
	for _, oe := range shared.list {
		oe.Field = strings.Replace(oe.Field, site.path+".effect", site.path+".hit_effect", 1)
		c.list = append(c.list, oe)
	}
	return c.err()
}

// forSharedCheck is mods as the shared check reads them, which refuses what only a hit's effect may say: except_source
// is taken off the attack_disadvantage, the one kind that reads it, and a slow within its bounds is read as the same
// number of feet added.
func forSharedCheck(mods []EffectModifier) []EffectModifier {
	out := slices.Clone(mods)
	for i := range out {
		switch {
		case out[i].Kind == ModifierAttackDisadvantage:
			out[i].ExceptSource = false
		case isHitSlow(out[i]):
			out[i].Value = -out[i].Value
		}
	}
	return out
}

// isHitSlow says m takes from the speed what a hit's effect may: 5 to 60 ft, in steps of 5.
func isHitSlow(m EffectModifier) bool {
	ft := -m.Value
	return m.Kind == ModifierSpeedAdd && ft >= minHitSlowFt && ft <= maxHitSlowFt && ft%feetStep == 0
}

// keepHitEffects registers the EffectDef and the name of every hit_rider with a hit_effect, under its own key.
func (b *overlayBuilder) keepHitEffects() {
	for owner, effects := range b.n.effects {
		nth := 0
		for _, e := range effects {
			if e.Type != "hit_rider" {
				continue
			}
			nth++
			if e.HitEffect != nil {
				key, name := HitEffectKey(owner, nth), b.n.namePT(owner)
				b.n.namesPT[key] = name
				b.n.riderEffects[key] = hitEffectDef(key, name, e)
			}
		}
	}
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
