package rules

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// A table cantrip that is a melee weapon attack (TableSpell.WeaponAttack): what the builder checks and
// keeps, and the attack lines the sheet gets, one for each melee weapon line the cantrip can be made with.

// cantripTiers are the character levels at which a cantrip's dice grow.
var cantripTiers = [4]int{1, 5, 11, 17}

// tierCount is how many dice a cantrip rolls at the character level: base, and per more for each tier above the first.
func tierCount(base, per, level int) int {
	for _, t := range cantripTiers[1:] {
		if level >= t {
			base += per
		}
	}
	return base
}

// MaxAttackKeyLen is the longest attack key a request may name and a row may keep: a weapon cantrip's line is a
// spell's key, "@" and a weapon line's key, and the longest of those is a table option's pseudo weapon line. The
// columns pending_damages.attack_key and roll_mode_requests.attack_key take the same.
const MaxAttackKeyLen = 200

// CantripSpellKey is the spell of an attack line's key: the spell of a cantrip made with a weapon, else the key
// itself. It reads the key weaponCantripRow builds, whose spell is a table's and so ends at the first "@mesa".
func CantripSpellKey(key string) string {
	if spell, weapon, ok := strings.Cut(key, tableSuffix+"@"); ok && weapon != "" {
		return spell + tableSuffix
	}
	return key
}

// HeldSpell is the key and the Portuguese name of the spell of a readied action of the key and name: an action held
// under a cantrip's line key is its spell, named by names.
func HeldSpell(key, name string, names func(string) string) (spell, spellName string) {
	if spell = CantripSpellKey(key); spell != key {
		return spell, names(spell)
	}
	return key, name
}

// The bounds of the distance from the target to a second creature, in feet, on the feetStep grid.
const (
	minSecondWithinFt = 5
	maxSecondWithinFt = 30
)

// TableSpellTierDamage is damage of a weapon attack cantrip: plain dice at level 1 (empty: none) and the dice
// added at each tier above it, of the same die. AddsModifier adds the spellcasting modifier.
type TableSpellTierDamage struct {
	Type, Dice, PerTier string
	AddsModifier        bool
}

// TableSpellSecondCreature is the damage to another creature within WithinFt feet of the target.
type TableSpellSecondCreature struct {
	Damage   TableSpellTierDamage
	WithinFt int
}

// TableSpellWeaponAttack is what a weapon attack cantrip adds to the weapon's attack: at least one of the three.
type TableSpellWeaponAttack struct {
	Hit    *TableSpellTierDamage
	Second *TableSpellSecondCreature
	OnMove *TableSpellTierDamage
}

// CantripDice is the dice a weapon attack cantrip adds at the character's level.
type CantripDice struct {
	Count, Sides int
	DamageType   string
}

// CantripSecond is the damage to a second creature at the character's level: the dice (Count 0: none), the
// casting modifier when the spell adds it, and how far from the target the creature may be.
type CantripSecond struct {
	CantripDice
	Bonus, WithinFt int
}

// CantripAdds is what a weapon attack cantrip adds at the character's level; a part it does not add yet is nil.
type CantripAdds struct {
	Hit *CantripDice `json:",omitempty"`
	// HitBonus is the fixed damage the table's options add to the hit's dice, of their type.
	HitBonus int            `json:",omitempty"`
	Second   *CantripSecond `json:",omitempty"`
	OnMove   *CantripDice   `json:",omitempty"`
}

// weaponCantrip is a checked TableSpellWeaponAttack, its dice parsed.
type weaponCantrip struct {
	hit, second, onMove *tierDamage
	withinFt            int
}

type tierDamage struct {
	damageType       string
	base, per, sides int
	addsModifier     bool
}

// at is the dice at the character level, nil when there are none.
func (t *tierDamage) at(level int) *CantripDice {
	if t == nil {
		return nil
	}
	n := tierCount(t.base, t.per, level)
	if n == 0 {
		return nil
	}
	return &CantripDice{Count: n, Sides: t.sides, DamageType: t.damageType}
}

// checkSpellWeapon checks a table spell's weapon attack and returns it parsed, nil when the spell has none.
// Every field that is wrong is reported at its own path.
func (b *overlayBuilder) checkSpellWeapon(c *entryErrors, key, path string, ts *TableSpell, target SpellTarget) *weaponCantrip {
	w := ts.WeaponAttack
	if w == nil {
		return nil
	}
	checkWeaponCantripShape(c, key, path, ts, target)
	if w.Hit == nil && w.Second == nil && w.OnMove == nil {
		c.at(key, path, ".weapon_attack", ReasonValue, "a weapon attack adds at least one of: damage on the hit, damage to a second creature, damage on the move")
	}
	out := &weaponCantrip{}
	if w.Hit != nil {
		out.hit = b.checkTierDamage(c, key, path, ".weapon_attack.hit", *w.Hit, false)
	}
	if s := w.Second; s != nil {
		out.second = b.checkTierDamage(c, key, path, ".weapon_attack.second.damage", s.Damage, true)
		out.withinFt = s.WithinFt
		if s.WithinFt < minSecondWithinFt || s.WithinFt > maxSecondWithinFt || s.WithinFt%feetStep != 0 {
			c.at(key, path, ".weapon_attack.second.within_ft", ReasonLimit, "the second creature is within %d to %d feet, in steps of 5", minSecondWithinFt, maxSecondWithinFt)
		}
	}
	if w.OnMove != nil {
		out.onMove = b.checkTierDamage(c, key, path, ".weapon_attack.on_move", *w.OnMove, false)
	}
	return out
}

// checkWeaponCantripShape checks what a spell that is a weapon attack is: a cantrip of one action on one
// creature, at touch or a distance, with nothing else that resolves it.
func checkWeaponCantripShape(c *entryErrors, key, path string, ts *TableSpell, target SpellTarget) {
	if ts.Level != 0 {
		c.at(key, path, ".level", ReasonValue, "a weapon attack spell is a cantrip")
	}
	if ts.CastingTime.Unit != CastAction {
		c.at(key, path, ".casting_time.unit", ReasonValue, "a weapon attack cantrip takes one action")
	}
	if target.Kind != TargetCreature {
		c.at(key, path, ".target.kind", ReasonValue, "a weapon attack cantrip targets one creature")
	}
	if ts.Range.Kind != RangeTouch && ts.Range.Kind != RangeRanged {
		c.at(key, path, ".range.kind", ReasonValue, "a weapon attack cantrip has the range Touch (Toque) or a distance")
	}
	if ts.Attack != "" || ts.Save != nil || len(ts.Damage) > 0 || ts.Heal != nil || ts.Effect != nil || ts.Zone != nil || ts.Summon != nil {
		c.at(key, path, ".weapon_attack", ReasonValue, "a weapon attack cantrip has no spell attack, saving throw, damage, healing, effect, area or summon of its own")
	}
}

// checkTierDamage checks one damage of a weapon attack at the path `at`; modifierOK says it may add the modifier.
func (b *overlayBuilder) checkTierDamage(c *entryErrors, key, path, at string, d TableSpellTierDamage, modifierOK bool) *tierDamage {
	if !b.base.isLiveDamageType(d.Type) {
		c.at(key, path, at+".damage_type_key", ReasonReference, "damage type %q is not in the SRD", d.Type)
	}
	if d.AddsModifier && !modifierOK {
		c.at(key, path, at+".adds_modifier", ReasonValue, "only the second creature's damage adds the modifier")
	}
	out := &tierDamage{damageType: d.Type, addsModifier: d.AddsModifier}
	if d.Dice != "" {
		f, ok := plainDice(d.Dice)
		if !ok {
			c.at(key, path, at+".dice", ReasonValue, "damage dice %q are not plain dice of a d4, d6, d8, d10, d12, d20 or d100, such as 1d8", d.Dice)
			return out
		}
		out.base, out.sides = f.Count, f.Sides
	}
	switch {
	case d.PerTier != "":
		f, ok := plainDice(d.PerTier)
		if !ok || (out.sides != 0 && f.Sides != out.sides) {
			c.at(key, path, at+".per_tier", ReasonValue, "the dice per tier %q are not plain dice of the same die as the dice at level 1", d.PerTier)
			return out
		}
		out.per, out.sides = f.Count, f.Sides
	case d.Dice == "" && (!modifierOK || !d.AddsModifier):
		c.at(key, path, at+".per_tier", ReasonValue, "damage with no dice at level 1 needs the dice per tier")
	}
	return out
}

// weaponCantripRows are the sheet's lines of the weapon attack cantrips the character has, one for each melee
// line of the given ones: the weapon's line with the spell's facts. It also says whether there is such a line.
func (x *deriver) weaponCantripRows(lines []Attack) []Attack {
	melee := slices.DeleteFunc(lines, func(a Attack) bool { return !a.Melee || a.Improvised })
	x.d.HasMeleeWeapon = len(melee) > 0
	var out []Attack
	for _, src := range x.weaponCantripSources() {
		w, s := x.c.spellWeapons[src.key], x.c.spells[src.key]
		adds := x.cantripAdds(w, src.ability)
		spellFt := feet(s.Range)
		if s.Range == "Touch" {
			spellFt = unarmedReachFt
		}
		for _, line := range melee {
			out = append(out, x.weaponCantripRow(src.key, s.Name, line, spellFt, adds))
		}
	}
	return out
}

// cantripSource is a weapon attack cantrip the character has, and the casting ability it is made with.
type cantripSource struct {
	key     string
	ability Ability
}

// weaponCantripSources are the weapon attack cantrips the character makes, each once: first the ones picked through a
// class's feature, then the ones a class casts
// (typed on the sheet or picked through a feature), then the ones only a grant gives at will, with its ability.
// A grant with a limit of uses is none: a line would spend no use.
func (x *deriver) weaponCantripSources() []cantripSource {
	var out []cantripSource
	add := func(key string, ability Ability) {
		if x.c.spellWeapons[key] == nil || x.c.spells[key] == nil || slices.ContainsFunc(out, func(s cantripSource) bool { return s.key == key }) {
			return
		}
		out = append(out, cantripSource{key: key, ability: ability})
	}
	for _, p := range x.classFeaturePicks() {
		add(p.key, p.ability)
	}
	for _, key := range x.classCantrips() {
		if s := x.c.spells[key]; s != nil {
			if sc := x.casterFor(s); sc != nil {
				add(key, sc.Ability)
			}
		}
	}
	for _, g := range x.d.GrantedSpells {
		if g.AtWill && !g.AbilityPending && !g.RitualOnly {
			add(g.Spell.Key, g.Ability)
		}
	}
	return out
}

// classFeaturePicks are the cantrips picked through a class's or a subclass's feature (Pact of the Tome), not typed on
// the sheet: each is made with that class's casting ability, whatever the order of the classes.
func (x *deriver) classFeaturePicks() []cantripSource {
	var out []cantripSource
	for _, k := range x.b.FeatureChoices {
		choiceKey, spell, ok := SplitScopedChoice(k)
		if !ok || slices.Contains(x.b.Cantrips, spell) || !x.grantsSpells(choiceKey) {
			continue
		}
		feature, _, _ := strings.Cut(choiceKey, textSeparator)
		class := x.classOfFeature(feature)
		for _, sc := range x.d.Spellcasting {
			if sc.Class == class {
				out = append(out, cantripSource{key: spell, ability: sc.Ability})
			}
		}
	}
	return out
}

// classOfFeature is the class of a class or subclass feature, "" for any other.
func (x *deriver) classOfFeature(feature string) string {
	for _, f := range x.d.Features {
		if f.Key != feature {
			continue
		}
		if sub, ok := x.c.subclasses[f.Source]; ok {
			return sub.Class
		}
		if strings.HasPrefix(f.Source, "feature:") && f.Source != feature { // a chosen option (Pact of the Tome)
			return x.classOfFeature(f.Source)
		}
		return f.Source
	}
	return ""
}

// classCantrips are the keys a class may cast as a cantrip: the typed ones, then the prepared spells of the list.
func (x *deriver) classCantrips() []string {
	out := slices.Clone(x.b.Cantrips)
	for _, cs := range x.d.Spells {
		if cs.Prepared {
			out = append(out, cs.Spell.Key)
		}
	}
	return out
}

// weaponCantripRow is the line of the spell made with the weapon's line. Its reach is the shorter of the spell's
// distance and the weapon's melee reach, with no throw and no long range.
func (x *deriver) weaponCantripRow(spell, name string, line Attack, spellFt int, adds *CantripAdds) Attack {
	// A melee weapon reaches 5 ft, a longer rule's reach, or the range of a reach weapon that has no throw.
	reach := max(unarmedReachFt, line.ReachFt)
	if line.LongRangeFt == 0 {
		reach = max(reach, line.RangeFt)
	}
	a := line
	a.Key, a.CastSpellKey, a.WeaponKey = spell+"@"+line.Key, spell, line.Key
	a.Name, a.NamePT = name+" with "+line.Name, x.c.namePT(spell)+" com "+line.NamePT
	a.RangeFt, a.LongRangeFt, a.Thrown = min(spellFt, reach), 0, false
	a.ReachFt = 0
	if line.ReachFt > 0 && a.RangeFt > unarmedReachFt {
		a.ReachFt = a.RangeFt
	}
	a.MartialArts = false // the bonus unarmed strike follows the Attack action, which this is not
	a.Properties = slices.Clone(line.Properties)
	a.CantripAdds, a.CastAddsPT = adds, x.castAddsPT(adds)
	return a
}

// cantripAdds is what the cantrip adds at the character's level, nil when nothing yet.
func (x *deriver) cantripAdds(w *weaponCantrip, casting Ability) *CantripAdds {
	level := x.d.TotalLevel
	out := CantripAdds{Hit: w.hit.at(level), OnMove: w.onMove.at(level)}
	if s := w.second; s != nil {
		second := CantripSecond{CantripDice: CantripDice{DamageType: s.damageType}, WithinFt: w.withinFt}
		if d := s.at(level); d != nil {
			second.CantripDice = *d
		}
		if s.addsModifier {
			second.Bonus = x.mods[casting]
		}
		if second.Count > 0 || second.Bonus > 0 { // a modifier of 0 or less alone adds nothing
			out.Second = &second
		}
	}
	if out.Hit == nil && out.Second == nil && out.OnMove == nil {
		return nil
	}
	return &out
}

// nounDamageTypes are the damage types whose Portuguese name is a noun ("de fogo"); the others are adjectives.
var nounDamageTypes = []string{"damage-type:acid", "damage-type:bludgeoning", "damage-type:cold", "damage-type:fire", "damage-type:force", "damage-type:poison"}

// castAddsPT writes what a cantrip adds: "+1d8 trovejante no acerto; outra criatura a até 1,5 m: 1d8 + 3 de fogo".
func (x *deriver) castAddsPT(adds *CantripAdds) string {
	if adds == nil {
		return ""
	}
	kind := func(key string) string {
		name := x.c.namePT(key)
		if slices.Contains(nounDamageTypes, key) {
			return "de " + name
		}
		return name
	}
	var parts []string
	if h := adds.Hit; h != nil {
		dice := DiceFormula{Count: h.Count, Sides: h.Sides, Bonus: adds.HitBonus}
		text := strings.Replace(dice.Text(), "+", " + ", 1)
		parts = append(parts, "+"+text+" "+kind(h.DamageType)+" no acerto")
	}
	if s := adds.Second; s != nil {
		parts = append(parts, "outra criatura a até "+MetersPT(s.WithinFt)+": "+secondAmountPT(s)+" "+kind(s.DamageType))
	}
	if m := adds.OnMove; m != nil {
		parts = append(parts, diceText(m.Count, m.Sides)+" "+kind(m.DamageType)+" se o alvo se mover")
	}
	return strings.Join(parts, "; ")
}

// secondAmountPT writes the second creature's damage: "1d8 + 3", "1d8 - 1", "1d8" or the modifier alone.
func secondAmountPT(s *CantripSecond) string {
	if s.Count == 0 {
		return strconv.Itoa(s.Bonus)
	}
	text := diceText(s.Count, s.Sides)
	if s.Bonus != 0 {
		text += " " + cmp.Or(map[bool]string{true: "-"}[s.Bonus < 0], "+") + " " + strconv.Itoa(max(s.Bonus, -s.Bonus))
	}
	return text
}

// WholeAction says the line takes the whole action, as an attack cantrip does: a spell's line, or a cantrip
// made with a weapon, or the attack a table creature adds beside its base's. It is no attack of the Attack
// action (nor of a Multiattack) and never a bonus action attack.
func (a Attack) WholeAction() bool { return a.Added || a.Kind == "spell" || a.CastSpellKey != "" }

// MoveMarkName is the name of the weapon attack cantrip of the key that adds damage on a move, "" for any other spell.
func (c *Content) MoveMarkName(key string) string {
	w, s := c.c.spellWeapons[key], c.c.spells[key]
	if w == nil || w.onMove == nil || s == nil {
		return ""
	}
	return s.Name
}
