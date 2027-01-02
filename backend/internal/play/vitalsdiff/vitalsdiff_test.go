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
		{"temporary hit points absorb all in a form", wolf(30, 5, 11), wolf(30, 2, 11), 3},
		{"temporary hit points, then the beast", wolf(30, 5, 11), wolf(30, 0, 9), 7},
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

func TestBeastDamageRequestSharesTheBlow(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                string
		temp, amount        int32
		left, carried       int32
		wantTemp, wantOwnHP int32 // -1: the request leaves it
	}{
		{"no temporary hit points", 0, 7, 4, 0, -1, -1},
		{"the temporary ones take all", 8, 7, 11, 0, 1, -1},
		{"the temporary ones, then the beast", 5, 7, 9, 0, 0, -1},
		{"the beast falls exactly", 5, 16, 0, 0, 0, -1},
		{"all three", 5, 30, 0, 14, 0, 16},
		{"past the druid's own", 5, 100, 0, 84, 0, 0},
	} {
		now := &playv1.CharacterVitals{HitPointsCurrent: 30, HitPointsTemporary: tc.temp, WildShape: &playv1.WildShapeState{HitPointsCurrent: 11}}
		req, left, carried := BeastDamageRequest(now, tc.amount)
		temp, ownHP := int32(-1), int32(-1)
		if req.HitPointsTemporary != nil {
			temp = *req.HitPointsTemporary
		}
		if req.HitPointsCurrent != nil {
			ownHP = *req.HitPointsCurrent
		}
		got := [5]int32{left, carried, temp, ownHP, req.GetWildShapeHitPointsCurrent()}
		if want := [5]int32{tc.left, tc.carried, tc.wantTemp, tc.wantOwnHP, tc.left}; got != want {
			t.Errorf("%s: (left, carried, temporary, own, beast) = %v, want %v", tc.name, got, want)
		}
	}
}

func TestHitPointsSayWhatMoved(t *testing.T) {
	t.Parallel()
	of := func(hp, temp, top, beast int32) *playv1.CharacterVitals {
		v := &playv1.CharacterVitals{HitPointsCurrent: hp, HitPointsTemporary: temp, HitPointsMax: top}
		if beast >= 0 {
			v.WildShape = &playv1.WildShapeState{HitPointsCurrent: beast}
		}
		return v
	}
	was := NumbersOf(of(20, 3, 30, 11)).HitPoints()
	for _, tc := range []struct {
		name string
		now  *playv1.CharacterVitals
		want bool
	}{
		{"the same", of(20, 3, 30, 11), false},
		{"current", of(19, 3, 30, 11), true},
		{"temporary, upwards", of(20, 5, 30, 11), true},
		{"maximum alone", of(20, 3, 35, 11), true},
		{"the beast's", of(20, 3, 30, 4), true},
		{"the form ended", of(20, 3, 30, -1), true},
	} {
		if got := NumbersOf(tc.now).HitPoints() != was; got != tc.want {
			t.Errorf("%s: moved = %t, want %t", tc.name, got, tc.want)
		}
	}
}
