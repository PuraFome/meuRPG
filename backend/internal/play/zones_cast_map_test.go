package play

import (
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The cast of an area at a point reads the map the caller knows (#1636): what it refuses is what the preview refuses. The
// area itself runs over the real map. These tests need the database. Toren (5,7) sees 40 feet by his torch.

// A sphere picked past a wall the player does not know lands on the near side, and off the creature that stands there.
func TestTheCastOfASphereReadsTheMapTheCallerKnows(t *testing.T) {
	t.Parallel()
	f := newFogCaveWith(t, sphereCave(t))
	f.groupVision(t, false)
	c := f.cave
	c.zoneFight(t)
	c.mustMove(t, c.master, "Ogro", 13, 7)
	open := c.mustPreviewSphere(t, c.caio, 16, 7)
	f.paintWall(t, 14, 7)
	if f.seesSquare(t, c.caio, 14, 7) {
		t.Fatal("Toren's player sees the wall, so the test proves nothing")
	}
	if got := c.mustPreviewSphere(t, c.caio, 16, 7); !proto.Equal(got, open) {
		t.Errorf("preview = %v, want the open floor's %v", got, open)
	}
	c.castSphere(t, 2, 16, 7)
	c.wantSphereAt(t, 11, 7, true, false) // (13,7) holds the ogre and (12,7) Pensantus
}

// Careful Spell takes the creatures the preview lists, whether or not the area on the real map reaches them.
func TestCarefulSpellReadsTheMapTheCallerKnows(t *testing.T) {
	t.Parallel()
	f := newFogCaveWith(t, newCaveOf(t, 9, []string{thunderwave}, func(a *armed) *charactersv1.Character {
		res, err := a.caio.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
			CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, Name: "Toren",
			Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
				BaseScores: &rulesv1.AbilityScores{Strength: 8, Dexterity: 14, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 16}, RaceKey: "race:human",
				Classes:        []*charactersv1.ClassLevel{{ClassKey: "class:sorcerer", Level: 5}},
				KnownSpellKeys: []string{fireballSpell}, PreparedSpellKeys: []string{fireballSpell},
				FeatureChoiceKeys: []string{rules.MetamagicCareful},
			}}},
		}))
		if err != nil {
			t.Fatalf("CreateCharacter(Toren) error = %v", err)
		}
		return res.Msg.GetCharacter()
	}))
	f.groupVision(t, false)
	c := f.cave
	c.zoneFight(t)
	f.paintWall(t, 14, 7) // past the torch: the area from (18,7) comes into being on its near side, short of the goblin
	c.toughen(t, "Goblin")
	c.h.roller.queue(5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5)
	res, err := c.preview(t, c.caio, "Toren", fireballSpell, slotOfLevel(3), at(18, 7), nil)
	if err != nil {
		t.Fatalf("PreviewSpellArea() error = %v", err)
	}
	if got := res.GetOrigin().GetCol(); got != 18 {
		t.Fatalf("preview origin column %d, want 18: the player does not know the wall", got)
	}
	careful := func(r *playv1.CastSpellRequest) {
		r.Metamagic = []*playv1.MetamagicChoice{{Key: rules.MetamagicCareful, CarefulIds: []string{c.id(t, "Goblin")}}}
	}
	if _, err := c.castArea(t, c.caio, "Toren", fireballSpell, slotOfLevel(3), at(18, 7), nil, careful); err != nil {
		t.Fatalf("CastSpell() protecting a creature the preview holds: %v", err)
	}
	c.wantHP(t, "Goblin", 90)
}
