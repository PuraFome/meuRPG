package rules

import (
	"reflect"
	"testing"
)

// The fields these helpers reach by name do not exist yet, so the tests compile without them
// and fail saying which one is missing. Each name is written here only.

// fieldNamed is the field of the struct ptr points to.
func fieldNamed(t *testing.T, ptr any, name string) reflect.Value {
	t.Helper()
	v := reflect.ValueOf(ptr).Elem()
	f := v.FieldByName(name)
	if !f.IsValid() {
		t.Fatalf("%s has no field %s", v.Type().Name(), name)
	}
	return f
}

// setItemPart sets the part of the ability scores that magic items give.
func setItemPart(t *testing.T, b *Build, part map[Ability]int) {
	t.Helper()
	fieldNamed(t, b, "ItemAbilityBonuses").Set(reflect.ValueOf(part))
}

func itemPart(t *testing.T, b Build) map[Ability]int {
	t.Helper()
	part, _ := fieldNamed(t, &b, "ItemAbilityBonuses").Interface().(map[Ability]int)
	return part
}

// ownAndItem are the two parts of a derived score: the character's own and the items'.
func ownAndItem(t *testing.T, s AbilityScore) (own, item int) {
	t.Helper()
	return int(fieldNamed(t, &s, "OwnScore").Int()), int(fieldNamed(t, &s, "ItemBonus").Int())
}

func setSwapKnownSpell(t *testing.T, ch *LevelUpChoices, key string) {
	t.Helper()
	fieldNamed(t, ch, "SwapKnownSpell").SetString(key)
}

// swapOffer is one swap the offer lists: what may go, what may come and what is out of reach.
type swapOffer struct {
	Picks, Pool []NamedKey
	Blocked     []LevelUpBlockedOption
}

func offeredSwap(t *testing.T, o LevelUpOffer, name string) swapOffer {
	t.Helper()
	g := fieldNamed(t, &o, name).Addr().Interface()
	picks, _ := fieldNamed(t, g, "Picks").Interface().([]NamedKey)
	pool, _ := fieldNamed(t, g, "Pool").Interface().([]NamedKey)
	blocked, _ := fieldNamed(t, g, "Blocked").Interface().([]LevelUpBlockedOption)
	return swapOffer{Picks: picks, Pool: pool, Blocked: blocked}
}

func invocationSwapOf(t *testing.T, o LevelUpOffer) swapOffer {
	t.Helper()
	return offeredSwap(t, o, "InvocationSwap")
}

func knownSpellSwapOf(t *testing.T, o LevelUpOffer) swapOffer {
	t.Helper()
	return offeredSwap(t, o, "KnownSpellSwap")
}

// expandedSpellsOf are the expanded spells of the offer or of one of its subclasses (ptr).
func expandedSpellsOf(t *testing.T, ptr any) []string {
	t.Helper()
	keys, _ := fieldNamed(t, ptr, "ExpandedSpells").Interface().([]string)
	return keys
}
