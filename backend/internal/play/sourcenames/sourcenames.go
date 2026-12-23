// Package sourcenames writes, in an answer of an RPC, the name of each feature it names by its content key.
//
// A roll that a feature changed names the feature in Portuguese next to its content key (Reroll.source_name,
// RerollQuestion.source_name and every treated_as_source_name), so the screen can say "Dado Sortudo da Mesa" for a table
// feature, not only for the SRD ones it knows. The name is added to the answer of an RPC, after every rule of who reads
// what has run (RN-10, RN-20): it follows the key and appears only where the key is already there, which is the roller's
// player and the master. An entry the master retired or switched off has no name (RN-23).
package sourcenames

import (
	"sync"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"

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

// canName keeps what CanName worked out for each type.
var canName sync.Map // protoreflect.FullName -> bool

// CanName says whether a response of this type can hold a message that names a source: the type itself or any message
// reachable through its fields. It is worked out once per type, so the walk skips the answers that cannot.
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

// source is a message of a response that carries a key to name.
type source struct {
	msg   protoreflect.Message
	pairs []Pair
}

func collect(m protoreflect.Message, out *[]source) {
	if !CanName(m.Descriptor()) {
		return
	}
	if ps := Fields[m.Descriptor().FullName()]; len(ps) > 0 {
		*out = append(*out, source{msg: m, pairs: ps})
	}
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.IsMap():
			if fd.MapValue().Message() != nil {
				v.Map().Range(func(_ protoreflect.MapKey, mv protoreflect.Value) bool {
					collect(mv.Message(), out)
					return true
				})
			}
		case fd.Message() == nil:
		case fd.IsList():
			for i := range v.List().Len() {
				collect(v.List().Get(i).Message(), out)
			}
		default:
			collect(v.Message(), out)
		}
		return true
	})
}

// Fill writes the names of the keys m carries. namer is asked once, and only when some key is there; when it says it has
// none, nothing more is written.
func Fill(m protoreflect.Message, namer func() (func(string) string, bool)) {
	var found []source
	collect(m, &found)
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

// SheetAction is the name of the key among the attacks, the actions and the feature
// actions of a sheet, in that order; found says the sheet has the key.
func SheetAction(sheet link.Sheet, key string) (name string, found bool) {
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
