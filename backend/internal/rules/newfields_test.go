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

func setSwapKnownSpell(t *testing.T, ch *LevelUpChoices, key string) {
	t.Helper()
	ch.SwapKnownSpell = key
}

// swapOffer is one swap the offer lists: what may go, what may come and what is out of reach.
type swapOffer struct {
	Picks, Pool []NamedKey
	Blocked     []LevelUpBlockedOption
}

func offeredSwap(g SwapGroup) swapOffer {
	return swapOffer{Picks: g.Picks, Pool: g.Pool, Blocked: g.Blocked}
}

func invocationSwapOf(t *testing.T, o LevelUpOffer) swapOffer {
	t.Helper()
	return offeredSwap(o.InvocationSwap)
}

func knownSpellSwapOf(t *testing.T, o LevelUpOffer) swapOffer {
	t.Helper()
	return offeredSwap(o.KnownSpellSwap)
}

// expandedSpellsOf are the expanded spells of the offer or of one of its subclasses (ptr).
func expandedSpellsOf(t *testing.T, ptr any) []string {
	t.Helper()
	keys, _ := fieldNamed(t, ptr, "ExpandedSpells").Interface().([]string)
	return keys
}
