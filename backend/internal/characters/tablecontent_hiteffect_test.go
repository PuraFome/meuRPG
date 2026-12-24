package characters

import (
	"encoding/json"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

func chillRider() *rulesv1.TableEffect {
	return &rulesv1.TableEffect{
		Type: "hit_rider", Lasts: "start_of_holder_turn", DurationRounds: "2",
		HitEffect: &rulesv1.TableSpellEffect{
			PlayerLabelPt: "Frio nos Ossos",
			Modifiers: []*rulesv1.TableEffectModifier{{
				Kind: rulesv1.TableEffectModifierKind_TABLE_EFFECT_MODIFIER_KIND_ATTACK_DISADVANTAGE, ExceptSource: true,
			}},
		},
	}
}

// The fields of a hit_rider's lasting effect reach the rules from the stored TableEffect.
func TestTheFieldsOfAHitEffectReachTheRules(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(tableEffectsOf([]*rulesv1.TableEffect{chillRider()}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"lasts":"start_of_holder_turn"`, `"duration_rounds":"2"`, `"hit_effect":{`, `"except_source":true`, `Frio nos Ossos`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("effect = %s, want %s", raw, want)
		}
	}
}

// The rider of the sheet names the effect its hit leaves, for the combat to offer.
func TestTheSheetsHitRiderKeepsItsEffectKey(t *testing.T) {
	t.Parallel()
	got := hitRidersOf(rules.Derived{HitRiders: []rules.HitRider{{Key: "feature:x@mesa", EffectKey: "feature:x@mesa#hit1"}}})
	if len(got) != 1 || got[0].EffectKey != "feature:x@mesa#hit1" {
		t.Errorf("riders = %+v", got)
	}
}

// A pack file of the table keeps the three fields: exported and imported, the entry is the same.
func TestAHitEffectSurvivesAPackFile(t *testing.T) {
	t.Parallel()
	body := &rulesv1.TableSubclass{NamePt: "Guardião", Levels: []*rulesv1.TableSubclassLevel{{Level: 3, Features: []*rulesv1.TableFeature{{Effects: []*rulesv1.TableEffect{chillRider()}}}}}}
	pack := &rulesv1.TableContentPack{Format: PackFormat, Version: PackVersion, Entries: []*rulesv1.TableEntry{{
		Key: "subclass:guardiao@mesa", Kind: rulesv1.TableContentKind_TABLE_CONTENT_KIND_SUBCLASS,
		Body: &rulesv1.TableEntry_TableSubclass{TableSubclass: body},
	}}}
	file, err := storeJSON.Marshal(pack)
	if err != nil {
		t.Fatal(err)
	}
	read, unknown, err := readImportRequest(&rulesv1.ImportTableContentRequest{Mode: rulesv1.TableImportMode_TABLE_IMPORT_MODE_APPLY, PackJson: file})
	if err != nil {
		t.Fatal(err)
	}
	entries, violations := checkPack(read, unknown)
	if len(violations) != 0 || len(entries) != 1 || !proto.Equal(entries[0].body, body) {
		t.Errorf("entries = %v, violations = %v, want the body back", entries, violations)
	}
}

// A stored feature keeps the three fields, and a player does not read the label of the effect.
func TestAHitEffectIsStoredWholeAndItsLabelIsTheMasters(t *testing.T) {
	t.Parallel()
	body := &rulesv1.TableSubclass{Levels: []*rulesv1.TableSubclassLevel{{Level: 3, Features: []*rulesv1.TableFeature{{Effects: []*rulesv1.TableEffect{chillRider()}}}}}}
	raw, err := storeJSON.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	back := &rulesv1.TableSubclass{}
	if err := loadJSON.Unmarshal(raw, back); err != nil || !proto.Equal(back, body) {
		t.Fatalf("round trip = %v, %v; want %v", back, err, body)
	}
	seen := forPlayer(entryRow{kind: rulesv1.TableContentKind_TABLE_CONTENT_KIND_SUBCLASS, body: body}, nil, nil)
	ef := seen.body.(*rulesv1.TableSubclass).GetLevels()[0].GetFeatures()[0].GetEffects()[0]
	if ef.GetHitEffect().GetPlayerLabelPt() != "" || ef.GetHitEffect() == nil {
		t.Errorf("a player reads %v", ef)
	}
	if chill := body.GetLevels()[0].GetFeatures()[0].GetEffects()[0]; chill.GetHitEffect().GetPlayerLabelPt() == "" {
		t.Error("the master's entry lost its label")
	}
}
