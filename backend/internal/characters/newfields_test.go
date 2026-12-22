package characters

import (
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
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

func levelUpSwapOf(t *testing.T, o *charactersv1.LevelUpOptions, name protoreflect.Name) *charactersv1.LevelUpSwapGroup {
	t.Helper()
	g, _ := o.ProtoReflect().Get(protoField(t, o, name)).Message().Interface().(*charactersv1.LevelUpSwapGroup)
	return g
}

func invocationSwapOf(t *testing.T, o *charactersv1.LevelUpOptions) *charactersv1.LevelUpSwapGroup {
	t.Helper()
	return levelUpSwapOf(t, o, "invocation_swap")
}

func knownSpellSwapOf(t *testing.T, o *charactersv1.LevelUpOptions) *charactersv1.LevelUpSwapGroup {
	t.Helper()
	return levelUpSwapOf(t, o, "known_spell_swap")
}

// blockedKeys are the options of a swap that are out of reach, each with its reason.
func blockedKeys(t *testing.T, g *charactersv1.LevelUpSwapGroup) map[string]string {
	t.Helper()
	list := g.ProtoReflect().Get(protoField(t, g, "blocked")).List()
	out := map[string]string{}
	for i := range list.Len() {
		b, _ := list.Get(i).Message().Interface().(*charactersv1.LevelUpBlockedOption)
		out[b.GetOption().GetKey()] = b.GetReasonPt()
	}
	return out
}

// expandedKeysOf are the expanded spells of the options or of one of their subclasses.
func expandedKeysOf(t *testing.T, m proto.Message) []string {
	t.Helper()
	list := m.ProtoReflect().Get(protoField(t, m, "expanded_spell_keys")).List()
	var out []string
	for i := range list.Len() {
		out = append(out, list.Get(i).String())
	}
	return out
}

func setSwapKnownSpell(t *testing.T, ch *charactersv1.LevelUpChoices, key string) {
	t.Helper()
	ch.ProtoReflect().Set(protoField(t, ch, "swap_known_spell_key"), protoreflect.ValueOfString(key))
}
