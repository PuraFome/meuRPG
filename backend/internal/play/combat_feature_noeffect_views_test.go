package play

import (
	"context"
	"encoding/json"
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/riders"
)

// What each reader's line says of a feature's effect that took no hold (#869). These tests need no database.

// featureLine is the line of a feature's answer with the stored roll and reason, as the viewer reads it.
func featureLine(t *testing.T, v combatViewer, stored string, target playdb.Combatant) *playv1.CombatLogHitRider {
	t.Helper()
	var re riderEvent
	if err := json.Unmarshal([]byte(stored), &re); err != nil {
		t.Fatalf("read the event: %v", err)
	}
	e := &logEntry{ev: actionEvent{Key: riders.Feature, Target: target.ID, Rider: &re}}
	out := &playv1.CombatLogEntry{}
	e.fillHitRider(&logViewing{ctx: context.Background(), v: v, byID: map[string]playdb.Combatant{target.ID: target}}, out)
	return out.GetHitRider()
}

// A ward's refusal reads "no effect" to whoever would read the condition, with the reason for the master alone.
func TestAFeaturesWardedEffectReadsNoEffectToWhoReadsTheCondition(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		condition string
		reads     map[string]bool
	}{
		"an outward sign": {"condition:prone", map[string]bool{"master": true, "owner": true, "other": true}},
		"no outward sign": {"condition:frightened", map[string]bool{"master": true, "owner": true}},
	} {
		for who, v := range noEffectReaders() {
			t.Run(name+"/"+who, func(t *testing.T) {
				t.Parallel()
				stored := `{"choice":"apply","result":"failed","no_effect_why":` + jsonString(t, whyWarded) + `,"kept_off":"` + tc.condition + `"}`
				line := featureLine(t, v, stored, noEffectTarget(true))
				why := ""
				if who == "master" {
					why = whyWarded
				}
				if line.GetNoEffect() != tc.reads[who] || line.GetNoEffectReasonMaster() != why || line.GetNoEffectPt() != "" {
					t.Errorf("the line = %v; want no effect %v, reason %q", line, tc.reads[who], why)
				}
			})
		}
	}
}

// An immunity is the master's to read, after a save too, and no player's line changes by it.
func TestAFeaturesImmunityIsTheMastersToRead(t *testing.T) {
	t.Parallel()
	for who, v := range noEffectReaders() {
		t.Run(who, func(t *testing.T) {
			t.Parallel()
			passed := `{"choice":"apply","result":"saved"`
			immune := featureLine(t, v, passed+`,"no_effect_why":`+jsonString(t, whyImmune)+`}`, noEffectTarget(true))
			why := ""
			if who == "master" {
				why = whyImmune
			}
			if immune.GetNoEffectPt() != why || immune.GetNoEffect() {
				t.Errorf("the line = %v; want the reason %q and no other word", immune, why)
			}
			if who != "master" && !proto.Equal(immune, featureLine(t, v, passed+`}`, noEffectTarget(true))) {
				t.Errorf("a player tells an immunity from a passed save: %v", immune)
			}
		})
	}
}
