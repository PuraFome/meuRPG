package vitalsdiff

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

func TestDamageTaken(t *testing.T) {
	t.Parallel()
	own := func(hp, temp int32) *playv1.CharacterVitals {
		return &playv1.CharacterVitals{HitPointsCurrent: hp, HitPointsTemporary: temp}
	}
	wolf := func(hp, temp, beast int32) *playv1.CharacterVitals {
		v := own(hp, temp)
		v.WildShape = &playv1.WildShapeState{HitPointsCurrent: beast}
		return v
	}
	for _, tc := range []struct {
		name          string
		before, after *playv1.CharacterVitals
		want          int32
	}{
		{"hit points lost", own(30, 0), own(24, 0), 6},
		{"temporary hit points absorb part", own(30, 10), own(10, 0), 30},
		{"temporary hit points absorb all", own(30, 10), own(30, 4), 6},
		{"the beast's pool", wolf(30, 0, 11), wolf(30, 0, 5), 6},
		{"the beast falls and the rest carries over", wolf(30, 0, 11), own(29, 0), 12},
		{"the beast falls with the temporary hit points", wolf(30, 3, 11), own(28, 0), 16},
		{"a heal", own(10, 0), own(18, 0), 0},
		{"a correction upwards, beast and temporary", wolf(30, 0, 5), wolf(30, 8, 11), 0},
		{"a larger grant of temporary hit points", own(30, 3), own(30, 9), 0},
		{"a larger grant beside a loss", own(30, 3), own(25, 9), 5},
		{"a form taken", own(30, 0), wolf(30, 0, 11), 0},
		{"nothing changed", own(30, 5), own(30, 5), 0},
	} {
		if got := DamageTaken(tc.before, tc.after); got != tc.want {
			t.Errorf("%s: DamageTaken = %d, want %d", tc.name, got, tc.want)
		}
	}
}
