package combat

import (
	"slices"
	"testing"
)

// Faerie Fire (SRD 5.1): an outlined creature gets nothing from being invisible, so it has no
// invisible-attacker advantage and a dodging target sees it (#1402).
func TestAnOutlinedCreatureGetsNothingFromBeingInvisible(t *testing.T) {
	t.Parallel()
	invisible := []string{"condition:invisible"}
	tests := []struct {
		name               string
		outlined           bool
		wantUnseenAttacker bool // the invisible-attacker source
		wantDodge          bool // the Dodge's disadvantage
	}{
		{name: "plain invisible", wantUnseenAttacker: true},
		{name: "invisible and outlined", outlined: true, wantDodge: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := kinds(AttackMode(AttackScene{
				ReachFt:  5,
				Attacker: Creature{Conditions: invisible, Outlined: tt.outlined},
				Target:   Creature{Dodging: true},
			}).Sources)
			if slices.Contains(got, SourceInvisibleAttacker) != tt.wantUnseenAttacker || slices.Contains(got, SourceDodgingTarget) != tt.wantDodge {
				t.Errorf("sources = %v, want invisible attacker %v and dodge %v", got, tt.wantUnseenAttacker, tt.wantDodge)
			}
		})
	}
}
