package rules

import "strings"

// The line filter of weapon_rule, extra_damage and hit_rider (their `line`): the one attack line the effect goes with,
// on top of the weapon filter. The table writes the attack_name of a pseudo_weapon or natural_attack of the
// same entry, the key of a weapon of the content, or the key of the unarmed strike; the effect that is
// compiled carries the key of the line, so the sheet and the combat compare keys alone.

// contentLine says the line is the key of the unarmed strike or of a weapon of the content.
func (c *content) contentLine(line string) bool {
	eq, ok := c.equipment[line]
	return line == UnarmedStrikeKey || ok && eq.Weapon != nil
}

// line is the compile-time check of a line, already resolved to a line key.
func (x effectCompiler) line() error {
	l := x.e.Line
	if l == "" || x.c.contentLine(l) || strings.HasPrefix(l, "pseudo:") || strings.HasPrefix(l, "natural:") {
		return nil
	}
	return x.fail("line %q names no weapon of the content", l)
}

// checkLine checks the line of a weapon_rule, extra_damage or hit_rider of the table's content at its field and
// resolves it: the effect then carries the line's key, and the name of a line of the entry.
func (b *overlayBuilder) checkLine(site effectSite, e *Effect) error {
	if e.Line == "" || b.n.contentLine(e.Line) {
		return nil
	}
	lines := b.entryLines(site.owner, e.Line)
	switch len(lines) {
	case 0:
		return site.fail(".line", ReasonReference, "line %q names no weapon and no pseudo_weapon or natural_attack of this entry", e.Line)
	case 1:
		e.Line, e.lineName = lines[0].key, lines[0].name
		return nil
	}
	return site.fail(".line", ReasonValue, "line %q is ambiguous: %d attack lines of this entry have that name", e.Line, len(lines))
}

// entryLine is an attack line an entry gives: its key and its name.
type entryLine struct{ key, name string }

// entryLines are the pseudo_weapon and natural_attack lines of the owner's entry that have the name,
// ignoring case and accents.
func (b *overlayBuilder) entryLines(owner, name string) []entryLine {
	entry := owner
	for _, p := range b.pending {
		if p.owner == owner {
			entry = p.entry
		}
	}
	want := foldPT(strings.TrimSpace(name))
	var out []entryLine
	for _, p := range b.pending {
		if p.entry == entry {
			out = append(out, p.linesNamed(want)...)
		}
	}
	return out
}

// linesNamed are the attack lines of these effects whose folded name is want. The count takes every effect
// of the type, as the sheet's does, so the keys are the sheet's.
func (p pendingEffects) linesNamed(want string) []entryLine {
	var out []entryLine
	keys := map[string]func(string, int) string{"pseudo_weapon": PseudoWeaponKey, "natural_attack": NaturalAttackKey}
	nth := map[string]int{}
	for _, e := range p.effects {
		key, ok := keys[e.Type]
		if !ok {
			continue
		}
		nth[e.Type]++
		if foldPT(strings.TrimSpace(e.AttackName)) == want {
			out = append(out, entryLine{key: key(p.owner, nth[e.Type]), name: strings.TrimSpace(e.AttackName)})
		}
	}
	return out
}
