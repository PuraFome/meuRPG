package battleplan

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

func TestStartsHidden(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		own, forAll *bool
		want        bool
	}{
		"nothing said is hidden":   {want: true},
		"the start's switch":       {forAll: new(false)},
		"its own shown wins":       {own: new(false), forAll: new(true)},
		"its own hidden wins":      {own: new(true), forAll: new(false), want: true},
		"its own, the start unset": {own: new(false)},
	} {
		if got := StartsHidden(&playv1.MonsterGroup{Hidden: tc.own}, tc.forAll); got != tc.want {
			t.Errorf("%s: StartsHidden() = %v, want %v", name, got, tc.want)
		}
	}
}
