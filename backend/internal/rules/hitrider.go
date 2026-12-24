package rules

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/PuraFome/meuRPG/backend/internal/rules/srd51"
)

// The hit_rider effect: what a hit offers the attacker, a push, a pull or a lasting effect (hitrider_effect.go), on
// one attack line, on the rays of a spell with an attack roll and no saving throw, or on every hit with a weapon or
// an unarmed strike. Deriving only lists the riders; the combat offers and applies them.

// Which way a hit_rider moves the target (its `forced_move`).
const (
	ForcedMovePush = "push"
	ForcedMovePull = "pull"
)

// MaxForcedMoveFt is the longest move of a hit_rider; the shortest, and the step, are feetStep.
const MaxForcedMoveFt = 60

var forcedMoves = []string{ForcedMovePush, ForcedMovePull}

var forcedMoveNms = map[string]string{ForcedMovePush: "Empurrar para longe", ForcedMovePull: "Puxar para perto"}

// HitRider is a hit_rider effect of a sheet: of a feature the character has, or of a table creature's own attack
// (creature_hitrider.go).
type HitRider struct {
	// Key is the feature that gives it (HitRiderKey), NamePT its name; Table says the feature is the table's. For a
	// creature's attack Key is the attack's action key and NamePT the move's ("Empurrão" or "Puxão").
	Key, NamePT string
	Table       bool
	// Line is the attack line, or the spell, whose hits offer it; empty is every hit with a weapon or an unarmed
	// strike.
	Line string
	// ForcedMove is one of the ForcedMove* constants and ForcedMoveFt the longest distance; empty and 0 when the hit
	// leaves an effect.
	ForcedMove   string
	ForcedMoveFt int
	// EffectKey is the key of the effect the hit leaves (Content.CombatEffect, HitEffectKey), not Key; "" for a move.
	EffectKey string
	// Frequency is ExtraDamageOncePerTurn or ExtraDamageEachHit, always set.
	Frequency string
	// SaveAbility is the ability of the target's saving throw and SaveDC its DC; empty and 0 without one.
	SaveAbility Ability
	SaveDC      int
	TextPT      string
}

// HitRiderKey is the key of the n-th hit_rider of a feature (from 1): each has its own "once a turn".
func HitRiderKey(owner string, n int) string {
	if n <= 1 {
		return owner
	}
	return owner + "#" + strconv.Itoa(n)
}

// hitRiderShape names the field of a hit_rider's closed values that is wrong and why (both "" when they are
// right). The line is checked apart, against the content.
func hitRiderShape(e *Effect) (field, msg string) {
	isAbility := func(k string) bool { _, ok := abilityIndex[Ability(k)]; return ok }
	if field, msg = hitRiderWhat(e); field != "" {
		return field, msg
	}
	switch {
	case e.Frequency != "" && !slices.Contains(extraDamageFrequencies, e.Frequency):
		return "frequency", fmt.Sprintf("unknown frequency %q", e.Frequency)
	case e.SaveAbility != "" && !isAbility(e.SaveAbility):
		return "save_ability", fmt.Sprintf("save_ability %q is not an ability", e.SaveAbility)
	case e.SaveAbility == "" && e.Ability != "":
		return "ability", "ability is of the DC of save_ability: there is no saving throw"
	case e.SaveAbility != "" && !isAbility(e.Ability):
		return "ability", "a saving throw needs ability, the one of its DC"
	}
	return "", ""
}

// hitRider checks a hit_rider as the content is compiled; its line is already a key.
func (x effectCompiler) hitRider() error {
	if _, msg := hitRiderShape(x.e); msg != "" {
		return x.fail("%s", msg)
	}
	if s, ok := x.c.spells[x.e.Line]; ok {
		if why := riderSpellRefusal(s); why != "" {
			return x.fail("line %q is %s", x.e.Line, why)
		}
		return nil
	}
	return x.line()
}

// checkHitRider checks a hit_rider of the table's content at its fields and resolves its line.
func (b *overlayBuilder) checkHitRider(site effectSite, e *Effect) error {
	if field, msg := hitRiderShape(e); field != "" {
		return site.fail("."+field, ReasonValue, "%s", msg)
	}
	if e.HitEffect != nil {
		if err := b.checkHitEffect(site, e); err != nil {
			return err
		}
	}
	if !strings.HasPrefix(e.Line, "spell:") {
		return b.checkLine(site, e)
	}
	s, ok := b.n.spells[e.Line]
	switch {
	case !ok:
		return site.fail(".line", ReasonReference, "line %q is not a spell of the content", e.Line)
	case riderSpellRefusal(s) != "":
		return site.fail(".line", ReasonValue, "line %q is %s", e.Line, riderSpellRefusal(s))
	}
	return nil
}

// riderSpellRefusal says why the spell cannot be the line of a hit_rider, "" when it can: it needs an attack roll,
// which is the hit that offers the move, and no saving throw, even beside an attack roll.
func riderSpellRefusal(s *srd51.Spell) string {
	switch {
	case s.AttackType == "":
		return "a spell with no attack roll"
	case s.SaveAbility != "":
		return "a spell with a saving throw"
	}
	return ""
}

// hitRiders fills Derived.HitRiders from the hit_rider effects the character has. A rider keeps its key while
// another of its feature is off.
func (x *deriver) hitRiders() {
	nth := map[string]int{}
	for _, a := range x.active {
		e := a.effect
		if e.Type != "hit_rider" {
			continue
		}
		nth[a.owner]++
		if !x.applies(a) {
			continue
		}
		key, effectKey := HitRiderKey(a.owner, nth[a.owner]), ""
		if e.HitEffect != nil {
			effectKey = HitEffectKey(a.owner, nth[a.owner])
		}
		x.d.HitRiders = append(x.d.HitRiders, HitRider{
			EffectKey: effectKey, Key: key, NamePT: x.c.namePT(a.owner), Table: isTableKey(a.owner),
			Line: e.Line, ForcedMove: e.ForcedMove, ForcedMoveFt: e.ForcedMoveFt,
			Frequency:   cmp.Or(e.Frequency, ExtraDamageOncePerTurn),
			SaveAbility: Ability(e.SaveAbility), SaveDC: hitRiderDC(x.d, e), TextPT: e.TextPT,
		})
	}
}

// hitRiderDC is 8 + the proficiency bonus of d + the modifier of the rider's ability in d's scores, 0 without a
// saving throw.
func hitRiderDC(d *Derived, e *Effect) int {
	if e.SaveAbility == "" {
		return 0
	}
	for _, a := range d.Abilities {
		if string(a.Ability) == e.Ability {
			return goadBaseDC + d.ProficiencyBonus + a.Modifier
		}
	}
	return 0
}

func forcedMoveValues() []MenuValue {
	return namedMenu(forcedMoves, func(k string) string { return forcedMoveNms[k] })
}
