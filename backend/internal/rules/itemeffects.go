package rules

import "slices"

// A magic item of the sheet is a source of effects while it is active (effects/item_effects.json).

// itemActive says the sheet's magic item gives its effects: it is listed, and attuned when the item
// asks for attunement. A listed item counts as worn for now. This is the only place that rule lives.
func (c *content) itemActive(it SheetMagicItem) bool {
	m, ok := c.magicItems[it.Key]
	if !ok || len(m.Variants) > 0 && !m.Standalone {
		return false
	}
	return !m.Attunement || it.Attuned
}

// activeItemKeys are the keys of the sheet's active magic items that have effects, in the order of the
// sheet, each once.
func (c *content) activeItemKeys(b Build) []string {
	var keys []string
	for _, it := range b.MagicItems {
		if len(c.effects[it.Key]) > 0 && c.itemActive(it) && !slices.Contains(keys, it.Key) {
			keys = append(keys, it.Key)
		}
	}
	return keys
}

// items makes the effects of the sheet's active magic items active, once per item. An item is no
// feature of the sheet and does not count among the keys it owns.
func (col *collector) items() {
	col.x.d.ItemEffects = col.x.c.activeItemKeys(col.x.b)
	for _, key := range col.x.d.ItemEffects {
		col.addEffects(key)
	}
}

// itemResistances adds the damage types the active items resist always, to the sheet's resistances,
// each type once over the whole list.
func (x *deriver) itemResistances(add func(damageType, source string)) {
	for _, key := range x.d.ItemEffects {
		for _, e := range x.c.effects[key] {
			if e.Type != "resistance" || kindOf(e) != ResistanceKindResist || e.While != ResistanceAlways || e.Except != "" {
				continue
			}
			for _, t := range e.DamageTypes {
				if t != DamageTypeAll && t != DamageTypeNonmagicalBPS {
					add(t, key)
				}
			}
		}
	}
}

// WithoutEffectsOf is for tests: it returns a copy of the content without the effects of the key
// (its entries in effects/*.json and in effects/damage_resistances.json). Everything else of the key stays,
// the content c itself is left unchanged.
func (c *Content) WithoutEffectsOf(key string) *Content {
	cp := *c.c
	cp.effects = make(map[string][]*Effect, len(c.c.effects))
	for k, v := range c.c.effects {
		if k != key {
			cp.effects[k] = v
		}
	}
	cp.resistances = make(map[string]Resistance, len(c.c.resistances))
	for k, v := range c.c.resistances {
		if k != key {
			cp.resistances[k] = v
		}
	}
	return &Content{c: &cp, refused: c.refused, stored: c.stored}
}
