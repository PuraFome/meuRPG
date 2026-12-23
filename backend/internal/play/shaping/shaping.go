// Package shaping holds what play works out from plain values alone, with no store: a digest, a length, the names and the
// dice and names a sheet or a cast has, and what a cast reveals.
package shaping

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dice"
	"github.com/PuraFome/meuRPG/backend/internal/platform/tablerules"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// StartDigest identifies what a StartEncounter asks for (every field but the idempotency key), so a
// retry with the same key and another request is told apart from a true retry. The event of the
// start keeps it; the monsters, their modes, the participants, the mode, the point and the name
// are all in it.
func StartDigest(req *playv1.StartEncounterRequest) string {
	c, ok := proto.Clone(req).(*playv1.StartEncounterRequest)
	if !ok {
		return "" // never: Clone returns the type it was given
	}
	c.IdempotencyKey = ""
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(c)
	if err != nil {
		return "" // never: a message of this package
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}

// JsonbTextLen is the length of the text form of compact JSON that the database checks:
// JSONB writes ": " and ", " where compact JSON writes ":" and ",", one byte more for
// each one outside a string.
func JsonbTextLen(compact []byte) int {
	n, inString, escaped := len(compact), false, false
	for _, b := range compact {
		switch {
		case escaped:
			escaped = false
		case inString && b == '\\':
			escaped = true
		case b == '"':
			inString = !inString
		case !inString && (b == ',' || b == ':'):
			n++
		}
	}
	return n
}

// RevealDecision says what a cast does to the hidden creatures it hit: reveal them,
// or ask the master. Neither means they stay hidden. The master's own choice wins;
// without it the table's rule decides, and a rule that asks makes the cast hold the
// turn, whoever casts.
func RevealDecision(rule tablerules.HiddenAreaHitRule, choice *bool) (reveal, ask bool) {
	if choice != nil {
		return *choice, false
	}
	switch rule {
	case tablerules.HiddenAreaHitsKeepHidden:
		return false, false
	case tablerules.HiddenAreaHitsAsk:
		return false, true
	}
	return true, false
}

// SheetActionName is the name of the key among the attacks, the actions and the feature
// actions of a sheet, in that order; found says the sheet has the key.
func SheetActionName(sheet link.Sheet, key string) (name string, found bool) {
	for _, a := range sheet.Attacks {
		if a.Key == key {
			return a.Name, true
		}
	}
	for _, a := range sheet.Actions {
		if a.Key == key {
			return a.Name, true
		}
	}
	for _, a := range sheet.FeatureActions {
		if a.Key == key {
			return a.Name, true
		}
	}
	return "", false
}

// WithoutDuplicatePin is the request as the caller sent it: what its idempotency key is bound to, so that the retry of a cast
// whose held d20 kept the duplicates' is the same request.
func WithoutDuplicatePin(req *playv1.CastSpellRequest) *playv1.CastSpellRequest {
	if req.GetDuplicatePin() == nil {
		return req
	}
	sent, _ := proto.Clone(req).(*playv1.CastSpellRequest)
	sent.DuplicatePin = nil
	return sent
}

// DefAtSlot is the effect as a cast levelsAbove slot levels above the spell's own makes it: the
// damage of its trigger grows (Acid Arrow's later damage). The catalogue's entry is not changed.
func DefAtSlot(def *rules.EffectDef, levelsAbove int) *rules.EffectDef {
	if slices.ContainsFunc(def.Modifiers, func(m rules.EffectModifier) bool { return m.Kind == rules.ModifierWeaponBonus }) {
		return weaponAtSlot(def, levelsAbove)
	}
	if def.Trigger == nil || def.Trigger.PerSlotLevel == "" || levelsAbove < 1 {
		return def
	}
	cast, trigger := *def, *def.Trigger
	trigger.Dice = trigger.DiceAt(levelsAbove)
	cast.Trigger = &trigger
	return &cast
}

// weaponAtSlot is a weapon bonus at the slot: +1, one more for each two levels above the spell's own, up to +3
// (Magic Weapon: +2 from a 4th level slot, +3 from a 6th).
func weaponAtSlot(def *rules.EffectDef, levelsAbove int) *rules.EffectDef {
	cast := *def
	cast.Modifiers = slices.Clone(def.Modifiers)
	for i, m := range cast.Modifiers {
		if m.Kind == rules.ModifierWeaponBonus {
			cast.Modifiers[i].Value = min(3, 1+max(levelsAbove, 0)/2)
		}
	}
	return &cast
}

// DefAtCast is the effect as this cast puts it: at its slot, and on the weapon it was cast on.
func DefAtCast(def *rules.EffectDef, sp link.Spell, slotLevel int) *rules.EffectDef {
	def = DefAtSlot(def, slotLevel-sp.Level)
	if sp.WeaponKey == "" {
		return def
	}
	cast := *def
	cast.Modifiers = slices.Clone(def.Modifiers)
	for i, m := range cast.Modifiers {
		if m.Kind == rules.ModifierWeaponBonus {
			cast.Modifiers[i].WeaponKey, cast.Modifiers[i].WeaponNamePT = sp.WeaponKey, sp.WeaponName
		}
	}
	return &cast
}

// SameStart says whether the stored event of a start was made by a request with this digest. An
// event written before the digest existed has none and is taken as the same.
func SameStart(payload []byte, digest string) bool {
	var ev struct {
		Digest string `json:"digest"`
	}
	if json.Unmarshal(payload, &ev) != nil || ev.Digest == "" {
		return true
	}
	return ev.Digest == digest
}

// SlotUsedAfter is the count of used slots after a spend or a give-back; false when a spend
// finds none free. A give-back above the total is cut to it, and never goes below 0.
func SlotUsedAfter(current, total, delta int32) (int32, bool) {
	used := current + delta
	if used > total {
		if delta >= 0 {
			return 0, false
		}
		used = total
	}
	return max(used, 0), true
}

// RollsDice says the spell rolls dice the caster must provide: a healing spell with
// dice (Supreme Healing uses the highest number instead of rolling) and a spell that
// gives temporary hit points.
func RollsDice(osp link.OutsideSpell) bool {
	switch osp.Effect {
	case link.EffectHeal:
		return osp.Spell.Heal != nil && osp.Spell.Heal.Count > 0 && !osp.Healing.Supreme
	case link.EffectTempHP:
		return osp.Spell.HP != nil && osp.Spell.HP.Pool.Count > 0
	}
	return false
}

// FitPrefix is how many of the first n items fit: the largest count from 1 to n
// for which fits is true (1 when none does: an item cannot be split further).
func FitPrefix(n int, fits func(count int) bool) int {
	for count := n; count > 1; count-- {
		if fits(count) {
			return count
		}
	}
	return min(n, 1)
}

// HitModifierOf is the weapon_hit_damage modifier of an effect's modifiers.
func HitModifierOf(mods []rules.EffectModifier) (rules.EffectModifier, bool) {
	i := slices.IndexFunc(mods, func(m rules.EffectModifier) bool { return m.Kind == rules.ModifierWeaponHitDamage })
	if i < 0 {
		return rules.EffectModifier{}, false
	}
	return mods[i], true
}

// HitDiceAt is the dice a weapon_hit_damage rolls when cast levelsAbove slot levels above the spell's own: Dice
// and PerSlotDice for each level, up to MaxDice when it has one.
func HitDiceAt(m rules.EffectModifier, levelsAbove int) int {
	n := m.Dice + m.PerSlotDice*max(levelsAbove, 0)
	if m.MaxDice > 0 {
		n = min(n, m.MaxDice)
	}
	return n
}

// HitModifiersAtSlot is the modifiers with each weapon_hit_damage worked out for the slot: its Dice set to what the
// slot gives and its PerSlotDice zeroed, so the row says what to roll. The given modifiers are not changed.
func HitModifiersAtSlot(mods []rules.EffectModifier, levelsAbove int) []rules.EffectModifier {
	out := slices.Clone(mods)
	for i, m := range out {
		if m.Kind == rules.ModifierWeaponHitDamage {
			out[i].Dice, out[i].PerSlotDice = HitDiceAt(m, levelsAbove), 0
		}
	}
	return out
}

// WithoutHitModifiers is the modifiers that are not a weapon_hit_damage: what a spell with both kinds of block puts
// on its targets (the hit modifier is the caster's alone).
func WithoutHitModifiers(mods []rules.EffectModifier) []rules.EffectModifier {
	return slices.DeleteFunc(slices.Clone(mods), func(m rules.EffectModifier) bool { return m.Kind == rules.ModifierWeaponHitDamage })
}

// OnlyHitModifiers is the weapon_hit_damage modifiers: what the caster's own row carries.
func OnlyHitModifiers(mods []rules.EffectModifier) []rules.EffectModifier {
	return slices.DeleteFunc(slices.Clone(mods), func(m rules.EffectModifier) bool { return m.Kind != rules.ModifierWeaponHitDamage })
}

// TargetSideOf is the effect a spell with a weapon_hit_damage leaves on its targets: the effect without the hit
// modifier, nil when nothing else is left (a spell that only adds damage to the caster's hits).
func TargetSideOf(def *rules.EffectDef) *rules.EffectDef {
	rest := WithoutHitModifiers(def.Modifiers)
	if len(rest) == 0 && len(def.Conditions) == 0 {
		return nil
	}
	cast := *def
	cast.Modifiers, cast.TagsPT = rest, rules.EffectTagsPT(rest)
	return &cast
}

// ClaimedTempHP is the modifiers with the claim on their temp_hp set to the pool the effect set (none when pool is 0).
// The modifier's value stays the spell's own number, which the card shows.
func ClaimedTempHP(mods []rules.EffectModifier, pool int) []byte {
	out := slices.Clone(mods)
	for i := range out {
		if out[i].Kind == rules.ModifierTempHP {
			out[i].Claim, out[i].Unclaimed = pool, pool == 0
		}
	}
	body, _ := json.Marshal(out)
	return body
}

// ManeuverFits says the maneuver goes on a roll of the kind: a check of the skill and the ability (its targets,
// when it lists any), a save of the ability (its ability, when it names one), the initiative or a weapon attack.
func ManeuverFits(m link.Maneuver, applies, skillKey, ability string) bool {
	if m.Applies != applies {
		return false
	}
	switch applies {
	case rules.ManeuverCheck:
		return len(m.Targets) == 0 || slices.ContainsFunc(m.Targets, func(t string) bool {
			return t == "check."+ability || (strings.HasPrefix(skillKey, "skill:") && t == "skill."+strings.TrimPrefix(skillKey, "skill:"))
		})
	case rules.ManeuverSave:
		return m.Ability == "" || m.Ability == ability
	case rules.ManeuverAttack:
		return true // any weapon attack; the attack roll refuses a spell attack and an NPC attacker (checkManeuver)
	}
	return true
}

// RequestHash is the request hash of a change whose handler builds its inputs apart from the
// request message: the hash of the values that tell it from another change, in order.
func RequestHash(parts ...string) *string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	h := hex.EncodeToString(sum[:])
	return &h
}

// HashDiffers says whether the hash kept with an event is not the request's: a change that
// reuses a key for another request. An event from before the hash was kept has none, and is
// replayed as it was.
func HashDiffers(stored, hash *string) bool {
	return stored != nil && (hash == nil || *stored != *hash)
}

// StoredEncounterID is the combat a stored event names in its payload, empty when it names none.
func StoredEncounterID(payload []byte) string {
	var ev struct {
		EncounterID string `json:"encounter_id"`
	}
	if json.Unmarshal(payload, &ev) != nil {
		return ""
	}
	return ev.EncounterID
}

// ParseTrapDice reads a trap's damage, "2d6" or a flat "1": the dice, and the
// flat number as a bonus on no dice.
func ParseTrapDice(s string) (dice.Expr, error) {
	if n, err := strconv.Atoi(s); err == nil {
		if n < 0 || n > 1000 {
			return dice.Expr{}, errors.New("a flat trap damage is 0 to 1000")
		}
		return dice.Expr{Modifier: n}, nil
	}
	return dice.Parse(s)
}
