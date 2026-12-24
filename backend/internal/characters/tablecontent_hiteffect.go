package characters

import (
	"google.golang.org/protobuf/reflect/protoreflect"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The label of a hit_rider's lasting effect is the master's, as a table spell's is: the other players read it only on
// the creatures, as the combat shows them. A hit_rider may be in any entry that has effects (a feature, an option, a
// trait, a feat), so the body is walked whole.

// eachHitEffect calls f for the effect of every hit_rider under m.
func eachHitEffect(m protoreflect.Message, f func(*rulesv1.TableSpellEffect)) {
	if e, ok := m.Interface().(*rulesv1.TableEffect); ok {
		if e.GetHitEffect() != nil {
			f(e.GetHitEffect())
		}
		return
	}
	m.Range(func(d protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case d.Kind() != protoreflect.MessageKind || d.IsMap():
		case d.IsList():
			for i := range v.List().Len() {
				eachHitEffect(v.List().Get(i).Message(), f)
			}
		default:
			eachHitEffect(v.Message(), f)
		}
		return true
	})
}

// hasHitLabel says m has the label of a hit's effect.
func hasHitLabel(m protoreflect.Message) (has bool) {
	eachHitEffect(m, func(e *rulesv1.TableSpellEffect) { has = has || e.GetPlayerLabelPt() != "" })
	return has
}

// stripHitLabels takes the labels of the hits' effects out of m, in place.
func stripHitLabels(m protoreflect.Message) {
	eachHitEffect(m, func(e *rulesv1.TableSpellEffect) { e.PlayerLabelPt = "" })
}
