package heldmsg_test

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/heldmsg"
)

func TestPinnedFacesDoNotChangeTheHashOfAnAppRoll(t *testing.T) {
	sent := &playv1.RollSceneCheckRequest{CampaignId: "c"}
	pinned := &playv1.RollSceneCheckRequest{CampaignId: "c"}
	heldmsg.PinExtra(pinned, []int32{4})
	if !slices.Equal(pinned.GetExtraDieFaces(), []int32{4}) {
		t.Fatalf("pinned faces = %v, want [4]", pinned.GetExtraDieFaces())
	}
	if !proto.Equal(heldmsg.HashForm(pinned, true), sent) || proto.Equal(heldmsg.HashForm(pinned, false), sent) {
		t.Errorf("an app roll's hash form leaves the faces out; a typed roll's keeps them")
	}
}

func TestFittingKeepsTheDiceThatHaveAFace(t *testing.T) {
	dice, faces := heldmsg.Fitting([]int{4, 4, 8}, func(sides int) int { return sides }, []int32{3, 6})
	if !slices.Equal(dice, []int{4}) || !slices.Equal(faces, []int32{3}) {
		t.Errorf("Fitting() = %v, %v; want the first d4 alone", dice, faces)
	}
}
