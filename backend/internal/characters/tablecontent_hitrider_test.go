package characters

import (
	"encoding/json"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The fields of a hit_rider reach the rules from the stored TableEffect.
func TestTheFieldsOfAHitRiderReachTheRules(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(tableEffectsOf([]*rulesv1.TableEffect{{Type: "hit_rider", ForcedMove: "pull", ForcedMoveFt: 15, SaveAbility: "str", Ability: "int"}}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"forced_move":"pull"`, `"forced_move_ft":15`, `"save_ability":"str"`, `"ability":"int"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("effect = %s, want %s", raw, want)
		}
	}
}

// The hit_rider of a table creature's attack reaches the rules from the stored entry, and one of another attack stays
// empty.
func TestTheHitRiderOfACreaturesAttackReachesTheRules(t *testing.T) {
	t.Parallel()
	c := tableCreatureOf(rules.TableEntry{}, &rulesv1.TableCreature{Attacks: []*rulesv1.TableCreatureAttack{
		{NamePt: "Disparo", HitRider: &rulesv1.TableEffect{Type: "hit_rider", ForcedMove: "push", ForcedMoveFt: 10, SaveAbility: "str", Ability: "int"}},
		{NamePt: "Coice"},
	}})
	got := c.Attacks[0].HitRider
	if got == nil || got.ForcedMove != "push" || got.ForcedMoveFt != 10 || got.SaveAbility != "str" || got.Ability != "int" || c.Attacks[1].HitRider != nil {
		t.Errorf("attacks = %+v", c.Attacks)
	}
}

// A creature's attack keeps its hit_rider through the store, and a hit_effect in it is refused at its field.
func TestTheHitRiderOfACreaturesAttackIsStoredAndItsEffectRefused(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	master, player := h.newUser("Samuel"), h.newUser("Dona")
	campaign := h.newCampaign(master, "Vale Seco", player)
	push := &rulesv1.TableEffect{Type: "hit_rider", ForcedMove: "push", ForcedMoveFt: 5}
	body := silverWolf()
	body.Attacks[0].HitRider = push
	made := master.addEntry(t, campaign, body)
	got := bodyMessage(master.entries(t, campaign)[made.GetKey()]).(*rulesv1.TableCreature).GetAttacks()[0].GetHitRider()
	if !proto.Equal(got, push) {
		t.Errorf("the stored hit_rider = %v, want %v", got, push)
	}

	bad := silverWolf()
	bad.NamePt = "Lobo de Vidro"
	bad.Attacks[0].HitRider = &rulesv1.TableEffect{Type: "hit_rider", HitEffect: &rulesv1.TableSpellEffect{Conditions: []string{"condition:prone"}}, Lasts: "end_of_holder_turn"}
	_, err := master.table.CreateTableEntry(t.Context(), connect.NewRequest(createReq(campaign, bad)))
	fields := map[string]string{}
	for _, v := range violationsOfErr(t, err) {
		fields[v.GetField()] = v.GetReason()
	}
	if fields["table_creature.attacks[0].hit_rider.hit_effect"] != rules.ReasonValue || len(fields) != 1 {
		t.Errorf("violations = %v, want one at table_creature.attacks[0].hit_rider.hit_effect", fields)
	}
}

// A hit_effect in a creature's attack is refused at its field through an update and a pack import, and a stored entry
// that holds one is left out when the table is read.
func TestAHitEffectOfACreaturesAttackIsRefusedByEveryWayIn(t *testing.T) {
	t.Parallel()
	const at = "table_creature.attacks[0].hit_rider.hit_effect"
	pt := newPackTable(t)
	made := pt.master.addEntry(t, pt.to, silverWolf())
	bad := silverWolf()
	bad.Attacks[0].HitRider = &rulesv1.TableEffect{Type: "hit_rider", HitEffect: &rulesv1.TableSpellEffect{Conditions: []string{"condition:prone"}}, Lasts: "end_of_holder_turn"}
	for name, way := range map[string]func(t *testing.T) []*rulesv1.TableContentViolation{
		"an update": func(t *testing.T) []*rulesv1.TableContentViolation {
			t.Helper()
			_, err := pt.master.table.UpdateTableEntry(t.Context(), connect.NewRequest(updateReq(pt.to, made.GetKey(), made.GetRevision(), bad)))
			return violationsOfErr(t, err)
		},
		"a pack import": func(t *testing.T) []*rulesv1.TableContentViolation {
			t.Helper()
			pack := &rulesv1.TableContentPack{Format: "meurpg.table-content", Version: 1, Entries: []*rulesv1.TableEntry{{
				Key: "creature:lobo-de-prata@mesa", Kind: rulesv1.TableContentKind_TABLE_CONTENT_KIND_CREATURE, NamePt: "Lobo de Prata",
				Body: &rulesv1.TableEntry_TableCreature{TableCreature: bad},
			}}}
			_, err := pt.importPack(pt.master, pt.from, pack, rulesv1.TableImportMode_TABLE_IMPORT_MODE_APPLY, "hit-effect")
			return violationsOfErr(t, err)
		},
		"a stored entry": func(t *testing.T) []*rulesv1.TableContentViolation {
			t.Helper()
			stored := storedEntry(rulesv1.TableContentKind_TABLE_CONTENT_KIND_CREATURE, "creature:lobo-de-prata@mesa", "Lobo de Prata", bad)
			_, out, err := buildTolerant(loadRules(t), []entryRow{stored}, 1, nil)
			if err != nil || len(out) != 1 {
				t.Fatalf("buildTolerant() left out %v, %v, want the entry", out, err)
			}
			return out[0].Violations
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := way(t)
			if len(got) != 1 || got[0].GetField() != at || got[0].GetReason() != rules.ReasonValue {
				t.Errorf("violations = %v, want one at %s", got, at)
			}
		})
	}
}
