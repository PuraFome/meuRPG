package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The log's line of changed conditions and the effect on a character outside a combat, for a target immune to a
// feature's effect against one it holds (#869). These tests need the database (MEURPG_TEST_DATABASE_URL).

const blindedCond = "condition:blinded"

// toldTwin is orlaFight's answered effect on a Ragna immune to Prone, or one it holds.
func toldTwin(t *testing.T, immune bool, edit func(*rulesv1.TableEffect)) (*armed, *playv1.Encounter) {
	t.Helper()
	effects := []*rulesv1.TableEffect{proneOnHit(rules.ExtraDamageEachHit, edit)}
	if immune {
		effects = append(effects, &rulesv1.TableEffect{Type: "condition_immunity", Conditions: []string{proneCond}})
	}
	a, e := orlaFight(t, effects...)
	a.applyAsMaster(t, e)
	return a, e
}

// conditionLines are the lines of changed conditions as each player reads them.
func (a *armed) conditionLines(t *testing.T, e *playv1.Encounter) map[string]string {
	t.Helper()
	out := map[string]string{}
	for who, u := range map[string]*user{"master": a.master, "Ragna's": a.caio, "Pensantus's": a.ana, "Brisa's": a.bia} {
		var lines []string
		for _, r := range a.log(t, u, e).GetRounds() {
			for _, l := range r.GetEntries() {
				if l.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_CONDITIONS_CHANGED {
					lines = append(lines, strings.Join(l.GetConditions(), ","))
				}
			}
		}
		out[who] = strings.Join(lines, "; ")
	}
	return out
}

// The master marks another condition on each twin and takes it off again: every player but the target's own reads the
// same two lines.
func TestTheConditionsLineOfAnImmuneTargetReadsAsAnyOther(t *testing.T) {
	t.Parallel()
	read := func(immune bool) map[string]string {
		a, e := toldTwin(t, immune, func(*rulesv1.TableEffect) {})
		kept := a.conditionsNow(t, "Ragna")
		for _, keys := range [][]string{append(slices.Clone(kept), blindedCond), kept} {
			if _, err := a.conditions(t, a.master, e, "Ragna", keys, true, false); err != nil {
				t.Fatalf("SetCombatantConditions(%v) error = %v", keys, err)
			}
		}
		return a.conditionLines(t, e)
	}
	immune, held := read(true), read(false)
	for _, who := range []string{"Pensantus's", "Brisa's"} {
		if immune[who] != held[who] || !strings.Contains(held[who], proneCond) || !strings.Contains(held[who], blindedCond) {
			t.Errorf("%s player reads %q of the immune target and %q of the other", who, immune[who], held[who])
		}
	}
	for _, who := range []string{"master", "Ragna's"} {
		if strings.Contains(immune[who], proneCond) || !strings.Contains(held[who], proneCond) {
			t.Errorf("%s reads %q and %q, want the truth", who, immune[who], held[who])
		}
	}
}

// effectConditionNames are the condition names of the one effect on a character, as each player reads them.
func (a *armed) effectConditionNames(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for who, u := range map[string]*user{"master": a.master, "Ragna's": a.caio, "Pensantus's": a.ana, "Brisa's": a.bia} {
		res, err := u.lasting.ListCharacterEffects(t.Context(), connect.NewRequest(&playv1.ListCharacterEffectsRequest{CampaignId: a.campaignID}))
		if err != nil {
			t.Fatalf("ListCharacterEffects() error = %v", err)
		}
		if len(res.Msg.GetEffects()) != 1 {
			t.Fatalf("%s reads %d effects, want one", who, len(res.Msg.GetEffects()))
		}
		out[who] = strings.Join(res.Msg.GetEffects()[0].GetConditionNamesPt(), ",")
	}
	return out
}

// An effect of rounds goes home with a character: outside the combat another player reads its conditions alike.
func TestTheEffectOnAnImmuneCharacterReadsAsAnyOtherOutsideTheCombat(t *testing.T) {
	t.Parallel()
	read := func(immune bool) map[string]string {
		a, e := toldTwin(t, immune, func(x *rulesv1.TableEffect) { x.Lasts, x.DurationRounds = "", "2" })
		a.endCombat(t, e)
		return a.effectConditionNames(t)
	}
	immune, held := read(true), read(false)
	for _, who := range []string{"Pensantus's", "Brisa's"} {
		if immune[who] != held[who] || held[who] == "" {
			t.Errorf("%s player reads %q of the immune character and %q of the other", who, immune[who], held[who])
		}
	}
	for _, who := range []string{"master", "Ragna's"} {
		if immune[who] != "" || held[who] == "" {
			t.Errorf("%s reads %q and %q, want the truth", who, immune[who], held[who])
		}
	}
}
