package characters

import (
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The proto fields these helpers reach by name do not exist yet, so the tests compile
// without them and fail saying which one is missing. Each name is written here only.

func protoField(t *testing.T, m proto.Message, name protoreflect.Name) protoreflect.FieldDescriptor {
	t.Helper()
	d := m.ProtoReflect().Descriptor()
	fd := d.Fields().ByName(name)
	if fd == nil {
		t.Fatalf("%s has no field %s", d.Name(), name)
	}
	return fd
}

// setItemPart sets the part of the ability scores that magic items give.
func setItemPart(t *testing.T, sheet *charactersv1.CharacterSheet, part *rulesv1.AbilityScores) {
	t.Helper()
	full := sheet.GetFull()
	full.ProtoReflect().Set(protoField(t, full, "item_ability_bonuses"), protoreflect.ValueOfMessage(part.ProtoReflect()))
}

func itemPart(t *testing.T, sheet *charactersv1.CharacterSheet) *rulesv1.AbilityScores {
	t.Helper()
	full := sheet.GetFull()
	part, _ := full.ProtoReflect().Get(protoField(t, full, "item_ability_bonuses")).Message().Interface().(*rulesv1.AbilityScores)
	return part
}

// ownAndItem are the two parts of a derived score: the character's own and the items'.
func ownAndItem(t *testing.T, a *rulesv1.DerivedAbility) (own, item int64) {
	t.Helper()
	m := a.ProtoReflect()
	return m.Get(protoField(t, a, "own_score")).Int(), m.Get(protoField(t, a, "item_bonus")).Int()
}

func invocationSwapOf(t *testing.T, o *charactersv1.LevelUpOptions) *charactersv1.LevelUpSwapGroup {
	t.Helper()
	g, _ := o.ProtoReflect().Get(protoField(t, o, "invocation_swap")).Message().Interface().(*charactersv1.LevelUpSwapGroup)
	return g
}
