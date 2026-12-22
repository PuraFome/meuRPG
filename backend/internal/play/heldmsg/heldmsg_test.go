package heldmsg

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

func TestPinFacesKeepsAPairOrATypedList(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		sent  []int32
		faces []int32
		want  []int32
	}{
		{"a pair", nil, []int32{14, 3}, []int32{14, 3}},
		{"one die typed as a list", []int32{14}, []int32{14}, []int32{14}},
		{"one die", nil, []int32{14}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := &playv1.RollAttackRequest{D20Faces: tc.sent}
			PinFaces(req, tc.faces)
			if got := req.GetD20Faces(); !slices.Equal(got, tc.want) {
				t.Errorf("PinFaces() kept %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSameApartFromPinsIgnoresOnlyThePins(t *testing.T) {
	t.Parallel()
	sent := &playv1.RollAttackRequest{AttackKey: "a"}
	pinned := &playv1.RollAttackRequest{AttackKey: "a", ModeReason: "r", D20Faces: []int32{2, 3}}
	if !SameApartFromPins(sent, pinned) {
		t.Error("SameApartFromPins() = false for the pinned request of the same attack")
	}
	if SameApartFromPins(sent, &playv1.RollAttackRequest{AttackKey: "b"}) {
		t.Error("SameApartFromPins() = true for another attack")
	}
}

func TestOnOfferLeavesOutTheAttackOfTheSameKey(t *testing.T) {
	t.Parallel()
	req := &playv1.RollAttackRequest{OpportunityOfferId: "AB", IdempotencyKey: "k"}
	cases := []struct {
		name, offer, key string
		want             bool
	}{
		{"another call", "ab", "other", true},
		{"a call with no key", "ab", "", true},
		{"the same key", "ab", "k", false},
		{"another offer", "cd", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := OnOffer(req, tc.offer, tc.key); got != tc.want {
				t.Errorf("OnOffer(%q, %q) = %v, want %v", tc.offer, tc.key, got, tc.want)
			}
		})
	}
}
