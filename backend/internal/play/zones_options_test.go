package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The turn options say how a spell that keeps an area is placed, from the zone's own row, so a screen can send the
// point the cast lays it with. These tests need the database (MEURPG_TEST_DATABASE_URL).

// wantPlacement is how the turn options must say an area spell is placed.
type wantPlacement struct {
	placement playv1.AreaPlacement
	size      int32
	rng       int32
}

func wantPlacements(t *testing.T, opts *playv1.GetTurnOptionsResponse, want map[string]wantPlacement) {
	t.Helper()
	for key, w := range want {
		st := spellTargetsOf(opts, key)
		if st == nil || st.GetPlacement() != w.placement || st.GetAreaSizeFt() != w.size || st.GetRangeFt() != w.rng {
			t.Errorf("%s: placement %v size %d range %d, want %v %d %d", key, st.GetPlacement(), st.GetAreaSizeFt(), st.GetRangeFt(), w.placement, w.size, w.rng)
		}
	}
}

// wantZonePlacements is wantPlacements for spells that all keep their area, placed or not. The cast of the
// ones that do not catch at the cast (all but Web, Grease and Entangle) hits nobody.
func wantZonePlacements(t *testing.T, opts *playv1.GetTurnOptionsResponse, want map[string]wantPlacement) {
	t.Helper()
	wantPlacements(t, opts, want)
	for key := range want {
		st := spellTargetsOf(opts, key)
		if !st.GetKeepsArea() {
			t.Errorf("%s: keeps_area false, want true", key)
		}
		none := key != webKey && key != greaseKey && key != entangleKey
		if st.GetCastHitsNobody() != none {
			t.Errorf("%s: cast_hits_nobody %v, want %v", key, st.GetCastHitsNobody(), none)
		}
	}
}

// zoneCaster is a caster of zone spells: the cave that has them, who casts, the class and level of an NPC with the
// same spells, and how each spell is placed on a map.
type zoneCaster struct {
	name  string
	cave  func(t *testing.T) *cave
	label string
	class string
	level int32
	want  map[string]wantPlacement
}

func zoneCasters() []zoneCaster {
	point, self := playv1.AreaPlacement_AREA_PLACEMENT_POINT, playv1.AreaPlacement_AREA_PLACEMENT_CASTER
	return []zoneCaster{
		{"druid", entangleCave, "Toren", "class:druid", 3, map[string]wantPlacement{entangleKey: {point, 20, 90}}},
		{"wizard", guardiansCave, "Pensantus", "class:wizard", 5, map[string]wantPlacement{greaseKey: {point, 10, 60}, webKey: {point, 20, 60}}},
		{"cleric", guardiansCave, "Toren", "class:cleric", 5, map[string]wantPlacement{spiritGuardiansKey: {self, 15, 0}}},
	}
}

// guardiansCave is the cave with Toren a cleric of level 5 who prepared Spirit Guardians and Pensantus a wizard of
// level 5 who knows Grease and Web.
func guardiansCave(t *testing.T) *cave {
	t.Helper()
	return newCaveOf(t, 5, []string{greaseKey, webKey}, func(a *armed) *charactersv1.Character {
		return a.caio.caster(t, a.campaignID, "Toren", "class:cleric", "race:human", 5, abilities(14, 12, 14, 16, 10),
			[]string{maceKey}, []string{sacredFlame}, nil, []string{spiritGuardiansKey})
	})
}

// playerOf is the player of a hero of the cave: Pensantus is Ana's, Toren is Caio's.
func (c *cave) playerOf(label string) *user {
	if label == "Pensantus" {
		return c.ana
	}
	return c.caio
}

const (
	tableWideZone = "spell:zona-larga@mesa"
	tableCubeAura = "spell:zona-cubica-seguidora@mesa"
)

// tableOptionsCave is the cave with Pensantus a wizard of level 5 who knows a table spell with a fixed cube of 10 feet
// at a distance and one with a cube of 15 feet that follows the caster.
func tableOptionsCave(t *testing.T) *cave {
	t.Helper()
	return newCaveOf(t, 5, []string{tableWideZone, tableCubeAura}, func(a *armed) *charactersv1.Character {
		both := rulesv1.TableZoneTrigger_TABLE_ZONE_TRIGGER_BOTH
		wide := tableZoneSpell("Zona Larga", false, both, false)
		wide.Target.SizeFt = 10
		aura := tableZoneSpell("Zona Cubica Seguidora", true, both, true)
		aura.Target.Shape = rulesv1.TableAreaShape_TABLE_AREA_SHAPE_CUBE
		for _, s := range []*rulesv1.TableSpell{wide, aura} {
			if err := addTableSpell(t, a, s); err != nil {
				t.Fatalf("CreateTableEntry(%s) error = %v", s.GetNamePt(), err)
			}
		}
		return a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, abilities(15, 13, 14, 10, 8), []string{battleaxe}, nil)
	})
}

// A table spell's zone is placed as the zone says, with its own size: at a point, or around the caster.
func TestTheTurnOptionsSayHowATableZoneSpellIsPlaced(t *testing.T) {
	t.Parallel()
	c := tableOptionsCave(t)
	e := c.passTo(t, c.zoneFight(t), "Pensantus")
	wantZonePlacements(t, c.mustOptions(t, c.ana, e, "Pensantus"), map[string]wantPlacement{
		tableWideZone: {playv1.AreaPlacement_AREA_PLACEMENT_POINT, 10, 60},
		tableCubeAura: {playv1.AreaPlacement_AREA_PLACEMENT_CASTER, 15, 0},
	})
}

// theatreZoneFight is zoneFight in a combat without a map.
func (c *cave) theatreZoneFight(t *testing.T) *playv1.Encounter {
	t.Helper()
	return c.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: c.ogre.GetId()}, {CharacterId: c.goblins.GetId()}},
		npcRolls: []int{2, 2},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 5},
		reveal:   []string{"Ogro", "Goblin"},
		theatre:  true,
	})
}

// Without a map the same spells are not placed: the caster lists who they touch. The cast still lays the zone, so it says
// whether it hits nobody, as on a map.
func TestTheTurnOptionsPlaceNoZoneSpellWithoutAMap(t *testing.T) {
	t.Parallel()
	casters := append(zoneCasters(), zoneCaster{name: "table spells", cave: tableOptionsCave, label: "Pensantus", want: map[string]wantPlacement{tableWideZone: {}, tableCubeAura: {}}})
	for _, zc := range casters {
		t.Run(zc.name, func(t *testing.T) {
			t.Parallel()
			c := zc.cave(t)
			e := c.passTo(t, c.theatreZoneFight(t), zc.label)
			none := map[string]wantPlacement{}
			for key := range zc.want {
				none[key] = wantPlacement{placement: playv1.AreaPlacement_AREA_PLACEMENT_UNSPECIFIED}
			}
			wantZonePlacements(t, c.mustOptions(t, c.playerOf(zc.label), e, zc.label), none)
		})
	}
}

// The master's options for an NPC with these spells say the same placement.
func TestTheTurnOptionsOfAnNPCSayHowEachZoneSpellIsPlaced(t *testing.T) {
	t.Parallel()
	for _, zc := range zoneCasters() {
		t.Run(zc.name, func(t *testing.T) {
			t.Parallel()
			c := zoneCave(t)
			var keys []string
			for key := range zc.want {
				keys = append(keys, key)
			}
			slices.Sort(keys)
			npc := c.master.npcSpellcaster(t, c.campaignID, "Conjuradora", zc.class, zc.level, keys)
			e := c.start(t, plan{
				npcs:     []*playv1.Participant{{CharacterId: npc.GetId()}},
				npcRolls: []int{20},
				players:  map[string]int32{"Toren": 1, "Pensantus": 1, "Brisa": 1},
				at:       map[string][2]int32{"Conjuradora": {5, 7}, "Toren": {3, 7}, "Brisa": {3, 8}, "Pensantus": {12, 7}},
			})
			wantZonePlacements(t, c.mustOptions(t, c.master, e, "Conjuradora"), zc.want)
		})
	}
}

// npcSpellcaster creates an NPC of the class and level who prepared the spells.
func (u *user) npcSpellcaster(t *testing.T, campaignID, name, class string, level int32, spells []string) *charactersv1.Character {
	t.Helper()
	sheet := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
		BaseScores: abilities(10, 14, 12, 16, 10), RaceKey: "race:human", Classes: []*charactersv1.ClassLevel{{ClassKey: class, Level: level}},
		PreparedSpellKeys: spells,
	}}}
	res, err := u.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_BOSS, Name: name, Sheet: sheet,
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(%s) error = %v", name, err)
	}
	return res.Msg.GetCharacter()
}

// Entangle cast at a point the turn options allow lays the zone and restrains who fails the Strength save.
func TestEntangleCastAsTheTurnOptionsSayRestrainsTheGoblin(t *testing.T) {
	t.Parallel()
	c := entangleCave(t)
	c.zoneFight(t)
	c.mustMove(t, c.master, "Toren", 17, 7)
	c.mustMove(t, c.master, "Goblin", 18, 3)
	st := spellTargetsOf(c.mustOptions(t, c.caio, c.get(t, c.master), "Toren"), entangleKey)
	const awayFt = 4 * 5 // the goblin's square is 4 squares from Toren's
	if st.GetPlacement() != playv1.AreaPlacement_AREA_PLACEMENT_POINT || st.GetRangeFt() < awayFt {
		t.Fatalf("the options do not say how Entangle is placed: placement %v range %d, want a point within reach of the goblin", st.GetPlacement(), st.GetRangeFt())
	}
	goblin := byLabel(t, c.get(t, c.master), "Goblin")
	c.h.roller.queue(5)
	c.mustCastArea(t, c.caio, "Toren", entangleKey, slotOfLevel(1), at(goblin.GetCol(), goblin.GetRow()), nil)
	c.oneZone(t, c.master, entangleKey)
	goblin = byLabel(t, c.get(t, c.master), "Goblin")
	if cardOf(t, goblin, entangleFx) == nil || !slices.Contains(goblin.GetConditions(), restrainedC) {
		t.Errorf("the goblin = %v, want it restrained", goblin)
	}
}

// Spirit Guardians cast as the turn options say, with the caster's own square, lays the aura around the cleric.
func TestSpiritGuardiansCastAsTheTurnOptionsSayLaysTheAura(t *testing.T) {
	t.Parallel()
	c := zoneCave(t)
	e := c.zoneFight(t)
	st := spellTargetsOf(c.mustOptions(t, c.caio, e, "Toren"), spiritGuardiansKey)
	if st.GetPlacement() != playv1.AreaPlacement_AREA_PLACEMENT_CASTER {
		t.Fatalf("the options do not say how Spirit Guardians is placed: placement %v, want around the caster", st.GetPlacement())
	}
	cleric := byLabel(t, c.get(t, c.master), "Toren")
	c.mustCastArea(t, c.caio, "Toren", spiritGuardiansKey, slotOfLevel(3), at(cleric.GetCol(), cleric.GetRow()), nil)
	z := c.oneZone(t, c.master, spiritGuardiansKey)
	if z.GetOrigin().GetCol() != cleric.GetCol() || z.GetOrigin().GetRow() != cleric.GetRow() || z.GetSizeFt() != st.GetAreaSizeFt() || z.GetMovement() != playv1.SpellZoneMovement_SPELL_ZONE_MOVEMENT_FOLLOWS_CASTER {
		t.Errorf("zone = %v, want a %d-foot aura that follows the cleric at (%d,%d)", z, st.GetAreaSizeFt(), cleric.GetCol(), cleric.GetRow())
	}
}

// The preview of a cast that lays the zone draws the squares the cast then lays: at the point, or around the caster when
// the point is the caster's own square.
func TestThePreviewOfAZoneSpellDrawsWhatTheCastLays(t *testing.T) {
	t.Parallel()
	for _, zc := range zoneCasters() {
		for key := range zc.want {
			t.Run(key, func(t *testing.T) {
				t.Parallel()
				c := zc.cave(t)
				c.passTo(t, c.zoneFight(t), zc.label)
				caster, u := byLabel(t, c.get(t, c.master), zc.label), c.playerOf(zc.label)
				slot := slotOfLevel(max(1, zoneSpellLevel[key]))
				own := &playv1.SpellOrigin{Col: caster.GetCol(), Row: caster.GetRow()}
				shown, err := c.preview(t, u, zc.label, key, slot, own, nil)
				if err != nil {
					t.Fatalf("PreviewSpellArea() error = %v", err)
				}
				c.mustCastArea(t, u, zc.label, key, slot, at(own.GetCol(), own.GetRow()), nil)
				laid := c.oneZone(t, c.master, key).GetSquares()
				if len(laid) == 0 || !sameSquares(shown.GetSquares(), laid) {
					t.Errorf("the preview drew %v, the cast laid %v", shown.GetSquares(), laid)
				}
			})
		}
	}
}

// zoneSpellLevel is the level of the spells of zoneCasters above the first.
var zoneSpellLevel = map[string]int32{webKey: 2, spiritGuardiansKey: 3}

// sameSquares says whether two answers name the same squares, in any order.
func sameSquares(a, b []*playv1.SpellOrigin) bool {
	in := map[[2]int32]bool{}
	for _, sq := range a {
		in[[2]int32{sq.GetCol(), sq.GetRow()}] = true
	}
	for _, sq := range b {
		if !in[[2]int32{sq.GetCol(), sq.GetRow()}] {
			return false
		}
	}
	return len(a) == len(b)
}
