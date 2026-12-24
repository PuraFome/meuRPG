package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// An incapacitated caster loses its concentration, and each spell's effect goes or stays by whether the spell takes
// concentration: Mirror Image takes none and stays. These tests need the database.
func TestTheEffectsOfAConcentrationGoWhenTheCasterIsStunned(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		spell, target string
		stays         bool
	}{
		{spell: "spell:blur", target: "Goblin"},
		{spell: "spell:barkskin", target: "Toren"},
		{spell: "spell:spider-climb", target: "Toren"},
		{spell: "spell:protection-from-evil-and-good", target: "Toren"},
		{spell: "spell:greater-invisibility", target: "Toren"},
		{spell: "spell:mirror-image", target: "Goblin", stays: true},
	} {
		t.Run(tc.spell, func(t *testing.T) {
			t.Parallel()
			a, e := newSnareFight(t)
			a.mustAddEffect(t, e, tc.spell, []string{tc.target}, func(r *playv1.AddLastingEffectRequest) {
				withCaster(t, a, "Goblin")(r)
				a.rounds(t, 3, "Goblin")(r)
			})
			if got := a.effectsOf(t, a.get(t, a.master), tc.target, tc.spell); len(got) == 0 {
				t.Fatalf("setup: %s has no effect of %s", tc.target, tc.spell)
			}
			a.setConditions(t, e, "Goblin", "condition:stunned")
			if got := len(a.effectsOf(t, a.get(t, a.master), tc.target, tc.spell)) > 0; got != tc.stays {
				t.Errorf("%s still on %s = %v, want %v", tc.spell, tc.target, got, tc.stays)
			}
			if got := a.concentrationAs(t, a.master, "Goblin"); got != "" {
				t.Errorf("the stunned caster still concentrates on %q", got)
			}
		})
	}
}
