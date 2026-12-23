// Package sourcewalk finds, in a message of the API, the messages a table of types says carry something to fill in: the
// names of the features a roll names by their content key.
package sourcewalk

import (
	"sync"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// Walker walks messages for the types of its table.
type Walker[P any] struct {
	fields map[protoreflect.FullName][]P
	// reach says whether a type can hold a message of the table, worked out once per type.
	reach sync.Map // protoreflect.FullName -> bool
}

// New is the walker of a table: what each message type of it carries.
func New[P any](fields map[protoreflect.FullName][]P) *Walker[P] { return &Walker[P]{fields: fields} }

// Found is a message of the table, with what its type carries.
type Found[P any] struct {
	Msg   protoreflect.Message
	Pairs []P
}

// CanReach says whether a message of this type can be or hold one of the table, so the walk skips the answers that cannot.
func (w *Walker[P]) CanReach(md protoreflect.MessageDescriptor) bool {
	if v, ok := w.reach.Load(md.FullName()); ok {
		if can, isBool := v.(bool); isBool {
			return can
		}
	}
	ok := w.reaches(md, map[protoreflect.FullName]bool{})
	w.reach.Store(md.FullName(), ok)
	return ok
}

func (w *Walker[P]) reaches(md protoreflect.MessageDescriptor, seen map[protoreflect.FullName]bool) bool {
	if _, ok := w.fields[md.FullName()]; ok {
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
		if m := fd.Message(); m != nil && w.reaches(m, seen) {
			return true
		}
	}
	return false
}

// Find appends to out the messages of the table that m is or holds.
func (w *Walker[P]) Find(m protoreflect.Message, out *[]Found[P]) {
	if !w.CanReach(m.Descriptor()) {
		return
	}
	if ps := w.fields[m.Descriptor().FullName()]; len(ps) > 0 {
		*out = append(*out, Found[P]{Msg: m, Pairs: ps})
	}
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.IsMap():
			if fd.MapValue().Message() != nil {
				v.Map().Range(func(_ protoreflect.MapKey, mv protoreflect.Value) bool {
					w.Find(mv.Message(), out)
					return true
				})
			}
		case fd.Message() == nil:
		case fd.IsList():
			for i := range v.List().Len() {
				w.Find(v.List().Get(i).Message(), out)
			}
		default:
			w.Find(v.Message(), out)
		}
		return true
	})
}
