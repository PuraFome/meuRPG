// Package sourcenames walks a response for the messages that name the source of a roll next to its content
// key, so the names can be filled. It reads proto reflection only.
package sourcenames

import (
	"sync"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// Finder finds the messages a predicate picks by their type. Whether a type can hold one is worked out once
// per type, so the walk skips the answers that cannot.
type Finder struct {
	named func(protoreflect.FullName) bool
	can   sync.Map // protoreflect.FullName -> bool
}

// New is a finder of the messages named says yes to.
func New(named func(protoreflect.FullName) bool) *Finder { return &Finder{named: named} }

// CanName says whether a message of this type can hold one the finder picks: the type itself or any message
// reachable through its fields.
func (f *Finder) CanName(md protoreflect.MessageDescriptor) bool {
	if v, ok := f.can.Load(md.FullName()); ok {
		if can, isBool := v.(bool); isBool {
			return can
		}
	}
	ok := f.reaches(md, map[protoreflect.FullName]bool{})
	f.can.Store(md.FullName(), ok)
	return ok
}

func (f *Finder) reaches(md protoreflect.MessageDescriptor, seen map[protoreflect.FullName]bool) bool {
	if f.named(md.FullName()) {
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
		if m := fd.Message(); m != nil && f.reaches(m, seen) {
			return true
		}
	}
	return false
}

// Each calls found for every message in m, m included, that the finder picks.
func (f *Finder) Each(m protoreflect.Message, found func(protoreflect.Message)) {
	if !f.CanName(m.Descriptor()) {
		return
	}
	if f.named(m.Descriptor().FullName()) {
		found(m)
	}
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.IsMap():
			if fd.MapValue().Message() != nil {
				v.Map().Range(func(_ protoreflect.MapKey, mv protoreflect.Value) bool {
					f.Each(mv.Message(), found)
					return true
				})
			}
		case fd.Message() == nil:
		case fd.IsList():
			for i := range v.List().Len() {
				f.Each(v.List().Get(i).Message(), found)
			}
		default:
			f.Each(v.Message(), found)
		}
		return true
	})
}
