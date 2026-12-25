package rules

import "cmp"

// The push or the pull a hit of a table creature's own attack offers the creature's owner (TableCreatureAttack.HitRider):
// the hit_rider of a feature, on the attack's own line. The check and the DC are the feature's (hitrider.go).

// creatureRiderNames are what the sheet calls a creature's rider, by the way it moves the target.
var creatureRiderNames = map[string]string{ForcedMovePush: "Empurrão", ForcedMovePull: "Puxão"}

// checkCreatureHitRider checks the hit_rider of an attack at at+".hit_rider": a move, with no hit_effect and nothing
// that says which hit or when, since the attack is the line and a creature has no state. A field the type does not take
// is refused only while the entry is written (Overlay.Strict), as a feature's is.
func (b *overlayBuilder) checkCreatureHitRider(c *entryErrors, key string, e *Effect, path, at string) {
	at += ".hit_rider"
	refuse := func(field, format string, args ...any) {
		c.at(key, path, at+"."+field, ReasonValue, format, args...)
	}
	switch {
	case e.Type != "hit_rider":
		refuse("type", "a creature's attack takes a hit_rider, not a %q", truncateRunes(e.Type, 40))
	case e.HitEffect != nil:
		refuse("hit_effect", "a creature's attack offers a push or a pull only")
	case e.Line != "":
		refuse("line", "the attack is the line")
	case e.While != "":
		refuse("while", "a creature has no state")
	case e.When != "":
		refuse("when", "a creature's attack takes no condition: frequency says how often it offers")
	default:
		if name := unusedField(e); b.strict[key] && name != "" {
			refuse(name, "the field %s is not used by a %s effect", name, e.Type)
			return
		}
		if field, msg := hitRiderShape(e); field != "" {
			refuse(field, "%s", msg)
		}
	}
}

// creatureHitRiders are what the hits of the own attacks of the table creature key offer, with d's proficiency bonus and
// scores for the DC; none for an SRD creature. Each attack's rider is keyed and lined by the attack's action.
func (c *content) creatureHitRiders(key string, d *Derived) (out []HitRider) {
	spec, ok := c.creatureSpecs[key]
	if !ok {
		return nil
	}
	for _, a := range spec.attacks {
		e := a.def.HitRider
		if e == nil {
			continue
		}
		action := attackKey(key, a.def.NamePT)
		out = append(out, HitRider{
			Key: action, Line: action, NamePT: creatureRiderNames[e.ForcedMove], Table: true,
			ForcedMove: e.ForcedMove, ForcedMoveFt: e.ForcedMoveFt, Frequency: cmp.Or(e.Frequency, ExtraDamageOncePerTurn),
			SaveAbility: Ability(e.SaveAbility), SaveDC: hitRiderDC(d, e), TextPT: e.TextPT,
		})
	}
	return out
}
