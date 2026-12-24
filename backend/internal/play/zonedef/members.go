package zonedef

import (
	"encoding/json"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

// A combat without a map keeps an area as a list of who is in it (spell_zones.members) and no square. The list has two
// groups: inside, and near, the second group a zone may have (the burning side of a wall, or who is near Flaming
// Sphere, which has that group alone).

// Member is one creature of the list.
type Member struct {
	ID   string `json:"id"`
	Near bool   `json:"near,omitempty"`
}

// Members is who is in a zone of a combat without a map, inside it or near it.
type Members []Member

// Listed is the list of the creatures a cast listed: each once, all inside.
func Listed(ids []string) Members {
	m := Members{}
	for _, id := range ids {
		m = m.With(id, false)
	}
	return m
}

// ReadMembers reads the list a zone row keeps: nil for the NULL of a zone on a map.
func ReadMembers(raw []byte) *Members {
	if raw == nil {
		return nil
	}
	m := Members{}
	_ = json.Unmarshal(raw, &m) // a value this package wrote
	return &m
}

// JSON is the list as the row keeps it: an array, empty when nobody is in the zone.
func (m Members) JSON() []byte {
	if m == nil {
		m = Members{}
	}
	body, _ := json.Marshal(m) // strings and booleans cannot fail to encode
	return body
}

func (m Members) at(id string) int {
	return slices.IndexFunc(m, func(o Member) bool { return o.ID == id })
}

// Has says the creature is in the list, in either group.
func (m Members) Has(id string) bool { return m.at(id) >= 0 }

// Inside says the creature is inside the area.
func (m Members) Inside(id string) bool {
	i := m.at(id)
	return i >= 0 && !m[i].Near
}

// Near says the creature is in the second group.
func (m Members) Near(id string) bool {
	i := m.at(id)
	return i >= 0 && m[i].Near
}

// With is the list with the creature in the group, moved there when it was in the other.
func (m Members) With(id string, near bool) Members {
	if i := m.at(id); i >= 0 {
		out := slices.Clone(m)
		out[i].Near = near
		return out
	}
	return append(slices.Clip(m), Member{ID: id, Near: near})
}

// Without is the list without the creature.
func (m Members) Without(id string) Members {
	return slices.DeleteFunc(slices.Clone(m), func(o Member) bool { return o.ID == id })
}

// Same says both lists hold the same creatures in the same groups, in any order.
func (m Members) Same(o Members) bool {
	if len(m) != len(o) {
		return false
	}
	for _, x := range m {
		if i := o.at(x.ID); i < 0 || o[i].Near != x.Near {
			return false
		}
	}
	return true
}

// Diff is what a change of the list did: who entered the area (was in no group, or only near it), who is near it now and
// was not, and who left both groups.
func Diff(before, after Members) (entered, nowNear, left []string) {
	for _, x := range after {
		switch {
		case !x.Near && !before.Inside(x.ID):
			entered = append(entered, x.ID)
		case x.Near && !before.Near(x.ID):
			nowNear = append(nowNear, x.ID)
		}
	}
	for _, x := range before {
		if !after.Has(x.ID) {
			left = append(left, x.ID)
		}
	}
	return entered, nowNear, left
}

// LaidFor is the spell of a cast that lays its zone, at the slot: AsZone, and in a combat without a map also an area, so
// that the listed creatures are held to no number of targets, as the creatures of any area are. A spell that keeps no
// zone is returned unchanged.
func LaidFor(sp link.Spell, slotLevel int, withoutMap bool) link.Spell {
	if _, ok := OfSpell(sp); !ok {
		return sp
	}
	sp = AsZone(sp, slotLevel)
	sp.Area = sp.Area || withoutMap
	return sp
}
