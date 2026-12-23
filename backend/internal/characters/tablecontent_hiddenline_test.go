package characters

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// An effect whose line names a spell or weapon that the players do not see is left out of what a player reads,
// whole: without its line it would read as an effect of every hit. Every name is invented.

const (
	secretSpell  = "spell:segredo@mesa"         //nolint:gosec // a content key, no credential
	secretWeapon = "weapon:lamina-secreta@mesa" //nolint:gosec // a content key, no credential
)

func linedEffects() []*rulesv1.TableEffect {
	return []*rulesv1.TableEffect{
		{Type: "hit_rider", ForcedMove: "push", ForcedMoveFt: 10, Line: secretSpell},
		{Type: "hit_rider", ForcedMove: "push", ForcedMoveFt: 15, Line: secretWeapon},
		{Type: "extra_damage", Value: "1", Line: secretSpell},
		{Type: "extra_damage", Value: "2", Line: secretWeapon},
		{Type: "weapon_rule", AttackBonus: 1, Line: secretSpell},
		{Type: "weapon_rule", AttackBonus: 2, Line: secretWeapon},
		{Type: "extra_damage", Value: "3", Line: "equipment:dagger"},
		{Type: "hit_rider", ForcedMove: "pull", ForcedMoveFt: 5},
	}
}

func linedFeature() *rulesv1.TableFeature {
	return &rulesv1.TableFeature{NamePt: "Golpe", Effects: linedEffects(), Options: []*rulesv1.TableFeature{{NamePt: "Opção", Effects: linedEffects()}}}
}

// linedBodies are the bodies that carry effects, each with every case.
func linedBodies() map[string]tableBody {
	features := func() []*rulesv1.TableFeature { return []*rulesv1.TableFeature{linedFeature()} }
	return map[string]tableBody{
		"class":         &rulesv1.TableClass{Levels: []*rulesv1.TableClassLevel{{Features: features()}}},
		"subclass":      &rulesv1.TableSubclass{Levels: []*rulesv1.TableSubclassLevel{{Features: features()}}},
		"race":          &rulesv1.TableRace{Traits: features()},
		"subrace":       &rulesv1.TableSubrace{Traits: features()},
		"background":    &rulesv1.TableBackground{Feature: linedFeature()},
		"feat":          &rulesv1.TableFeat{Effects: linedEffects(), Options: features()},
		"option":        &rulesv1.TableOption{Effects: linedEffects()},
		"class feature": &rulesv1.TableClassFeature{Effects: linedEffects()},
	}
}

func TestAPlayerReadsNoEffectOfALineTheyMayNotRead(t *testing.T) {
	t.Parallel()
	hidden := func(k string) bool { return k == secretSpell || k == secretWeapon }
	for name, body := range linedBodies() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			before := proto.Clone(body)
			read := forPlayer(entryRow{body: body}, hidden, nil).body
			raw, err := protojson.Marshal(read)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), "segredo") || strings.Contains(string(raw), "lamina-secreta") {
				t.Errorf("a player reads a hidden line: %s", raw)
			}
			onlyReadableLines(t, effectsOf(read))
			if !proto.Equal(body, before) {
				t.Error("the stored entry, which the master reads, changed")
			}
		})
	}
}

// onlyReadableLines wants, of each list of effects, the two whose line a player may read.
func onlyReadableLines(t *testing.T, effects [][]*rulesv1.TableEffect) {
	t.Helper()
	if len(effects) == 0 {
		t.Fatal("no effects left to check")
	}
	for _, list := range effects {
		lines := make([]string, len(list))
		for i, e := range list {
			lines[i] = e.GetLine()
		}
		if !slices.Equal(lines, []string{"equipment:dagger", ""}) {
			t.Errorf("lines of the effects read = %q, want only the readable ones", lines)
		}
	}
}

// effectsOf are the effect lists of a body and of the options of its features.
func effectsOf(body tableBody) (out [][]*rulesv1.TableEffect) {
	var features []*rulesv1.TableFeature
	switch b := body.(type) {
	case *rulesv1.TableClass:
		features = b.GetLevels()[0].GetFeatures()
	case *rulesv1.TableSubclass:
		features = b.GetLevels()[0].GetFeatures()
	case *rulesv1.TableRace:
		features = b.GetTraits()
	case *rulesv1.TableSubrace:
		features = b.GetTraits()
	case *rulesv1.TableBackground:
		features = []*rulesv1.TableFeature{b.GetFeature()}
	case *rulesv1.TableFeat:
		out, features = append(out, b.GetEffects()), b.GetOptions()
	case *rulesv1.TableOption:
		out = append(out, b.GetEffects())
	case *rulesv1.TableClassFeature:
		out = append(out, b.GetEffects())
	}
	for _, f := range features {
		out = append(out, f.GetEffects())
		for _, o := range f.GetOptions() {
			out = append(out, o.GetEffects())
		}
	}
	return out
}
