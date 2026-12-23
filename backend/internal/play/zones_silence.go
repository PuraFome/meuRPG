package play

import (
	"context"
	"errors"
	"slices"

	"connectrpc.com/connect"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// What Silence does (SRD 5.1) to a creature entirely inside its sphere: it is immune to thunder damage, it is
// deafened, and it cannot cast a spell with a verbal component. Every combatant occupies one square, so
// "entirely inside" is zone.inside: that square being in the zone, or the creature listed without a map. The zone asks nobody and has no trigger: the three effects are read where they matter, from the
// zones of the combat. The deafened condition is derived, never stored, so it ends with the zone or the step out.

const (
	// silenceImmune is the damage type a creature in Silence is immune to.
	silenceImmune = "damage-type:thunder"
	// conditionDeafened is the condition a creature in Silence has.
	conditionDeafened = "condition:deafened"
)

// silencedBy says the combatant is entirely inside a Silence among the zones.
func silencedBy(zs []*zone, c playdb.Combatant) bool {
	for _, z := range zs {
		if z.def.Silences && z.inside(c) {
			return true
		}
	}
	return false
}

// silenceImmunity is the immunity to thunder damage that a Silence gives, as a step of the damage.
// The step names no source, so it tells a player nothing of a hidden caster's spell.
func silenceImmunity() combat.Modifier {
	return combat.Modifier{Kind: combat.StepImmunity, DamageTypes: []string{silenceImmune}}
}

// withSilenceDeaf gives each combatant entirely inside a Silence the deafened condition, for the view. The slice
// is a copy where it changes, so nothing stored is touched; a creature already deafened is left as it is.
func withSilenceDeaf(cs []playdb.Combatant, zs []*zone) []playdb.Combatant {
	var out []playdb.Combatant
	for i, c := range cs {
		if c.Defeated || !silencedBy(zs, c) || slices.Contains(c.Conditions, conditionDeafened) {
			continue
		}
		if out == nil {
			out = append([]playdb.Combatant(nil), cs...)
		}
		out[i].Conditions = append(append([]string(nil), c.Conditions...), conditionDeafened)
	}
	if out == nil {
		return cs
	}
	return out
}

// errMute is the refusal of a spell with a verbal component to a caster who cannot speak where it stands.
// It names no spell, so it tells a player nothing of a hidden caster's Silence.
func errMute() error {
	return connect.NewError(connect.CodeFailedPrecondition, errors.New("the caster cannot speak where it stands: a spell with a verbal component cannot be cast"))
}

// mutedIn says the combatant is entirely inside a Silence of the combat.
func mutedIn(ctx context.Context, q *playdb.Queries, encounterID string, who playdb.Combatant) (bool, error) {
	zs, err := readZonesOf(ctx, q, encounterID)
	if err != nil {
		return false, err
	}
	return silencedBy(zs, who), nil
}

// refuseMuted refuses the cast of a spell with a verbal component to a caster entirely inside a Silence.
func refuseMuted(ctx context.Context, c *combatTx, caster playdb.Combatant) error {
	muted, err := mutedIn(ctx, c.q, c.enc.ID, caster)
	if err != nil {
		return err
	}
	if muted {
		return errMute()
	}
	return nil
}

// checkSilence is the cast's refusal of a spell with a verbal component.
func (f *castFlow) checkSilence(ctx context.Context) error {
	if !f.sp.Verbal {
		return nil
	}
	return refuseMuted(ctx, f.c, f.caster)
}
