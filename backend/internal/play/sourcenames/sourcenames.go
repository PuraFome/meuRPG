// Package sourcenames finds, in the answer of an RPC, the content keys of the features that changed a roll, and fills the
// name beside each one.
package sourcenames

import (
	"sync"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Pair is a key field of a message type and the field that carries its name.
type Pair struct{ Key, Name protoreflect.Name }

// Fields is every message type that names a feature next to its content key. A test fails when a message of the
// protos has such a pair that is missing here, so a new field cannot go unnamed by accident.
var Fields = map[protoreflect.FullName][]Pair{
	"meurpg.play.v1.Reroll":                   {{"source_key", "source_name"}},
	"meurpg.play.v1.CountedDie":               {{"source_key", "source_name"}},
	"meurpg.play.v1.RerollQuestion":           {{"source_key", "source_name"}},
	"meurpg.play.v1.DiceRoll":                 {{"treated_as_source", "treated_as_source_name"}},
	"meurpg.play.v1.CheckRoll":                {{"treated_as_source", "treated_as_source_name"}},
	"meurpg.play.v1.EffectSaveResult":         {{"treated_as_source", "treated_as_source_name"}},
	"meurpg.play.v1.CombatLogHitRider":        {{"treated_as_source", "treated_as_source_name"}},
	"meurpg.play.v1.CombatLogEffect":          {{"treated_as_source", "treated_as_source_name"}},
	"meurpg.play.v1.ChannelDivinityTurn":      {{"treated_as_source", "treated_as_source_name"}},
	"meurpg.play.v1.LegendaryResistanceOffer": {{"treated_as_source", "treated_as_source_name"}},
	"meurpg.play.v1.Combatant":                {{"initiative_treated_as_source", "initiative_treated_as_source_name"}},
}

// canName keeps whether a response of this type can hold a message that names a source: the type itself or any message
// reachable through its fields. It is worked out once per type, so the walk skips the answers that cannot.
var canName sync.Map // protoreflect.FullName -> bool

// CanName says whether the answer can hold a key to name.
func CanName(md protoreflect.MessageDescriptor) bool {
	if v, ok := canName.Load(md.FullName()); ok {
		if can, isBool := v.(bool); isBool {
			return can
		}
	}
	ok := reaches(md, map[protoreflect.FullName]bool{})
	canName.Store(md.FullName(), ok)
	return ok
}

func reaches(md protoreflect.MessageDescriptor, seen map[protoreflect.FullName]bool) bool {
	if _, ok := Fields[md.FullName()]; ok {
		return true
	}
	if seen[md.FullName()] {
		return false
	}
	seen[md.FullName()] = true
	fields := md.Fields()
	for i := range fields.Len() {
		fd := fields.Get(i)
		if fd.IsMap() {
			fd = fd.MapValue()
		}
		if m := fd.Message(); m != nil && reaches(m, seen) {
			return true
		}
	}
	return false
}

// namedSource is a message of a response that carries a key to name.
type namedSource struct {
	msg   protoreflect.Message
	pairs []Pair
}

func collectSources(m protoreflect.Message, out *[]namedSource) {
	if !CanName(m.Descriptor()) {
		return
	}
	if ps := Fields[m.Descriptor().FullName()]; len(ps) > 0 {
		*out = append(*out, namedSource{msg: m, pairs: ps})
	}
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.IsMap():
			if fd.MapValue().Message() != nil {
				v.Map().Range(func(_ protoreflect.MapKey, mv protoreflect.Value) bool {
					collectSources(mv.Message(), out)
					return true
				})
			}
		case fd.Message() == nil:
		case fd.IsList():
			for i := range v.List().Len() {
				collectSources(v.List().Get(i).Message(), out)
			}
		default:
			collectSources(v.Message(), out)
		}
		return true
	})
}

// Fill fills the names of the keys the answer carries. namer reads the campaign's names, and is asked once, only for an
// answer that holds a key; it says false when they cannot be read.
func Fill(res proto.Message, namer func() (func(string) string, bool)) {
	var found []namedSource
	collectSources(res.ProtoReflect(), &found)
	fieldOf := func(m protoreflect.Message, n protoreflect.Name) protoreflect.FieldDescriptor {
		return m.Descriptor().Fields().ByName(n)
	}
	var name func(string) string
	for _, f := range found {
		for _, p := range f.pairs {
			key := f.msg.Get(fieldOf(f.msg, p.Key)).String()
			if key == "" {
				continue
			}
			if name == nil {
				var ok bool
				if name, ok = namer(); !ok {
					return
				}
			}
			f.msg.Set(fieldOf(f.msg, p.Name), protoreflect.ValueOfString(name(key)))
		}
	}
}
