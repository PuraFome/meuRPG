package leaktest

import (
	"strings"
	"testing"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1/rulesv1connect"
)

// The entry a player lists names no spell or weapon the table keeps from them in the `line` of an effect, and says
// nothing of that effect: a feature with a push, an extra damage and a weapon rule, each of one line (RN-23).

func TestTheEntriesAPlayerListsNameNoLineTheTableKeepsOut(t *testing.T) {
	ways := map[string]func(w *world, spell string){
		"a retired spell": func(w *world, spell string) {
			must(w.master.table.ArchiveTableEntry(w.t.Context(), rq(&rulesv1.ArchiveTableEntryRequest{CampaignId: w.campaign, Key: spell})))
		},
		"a switched off spell": func(w *world, spell string) {
			must(w.master.table.SetOptionSwitches(w.t.Context(), rq(&rulesv1.SetOptionSwitchesRequest{CampaignId: w.campaign, Switches: []*rulesv1.OptionSwitch{{Key: spell, Off: true}}})))
		},
	}
	for way, keepOut := range ways {
		t.Run(way, func(t *testing.T) {
			w := newWorld(t)
			spell, weapon := hiddenLineSpell(w), hiddenLineWeapon(w)
			class := must(w.master.table.CreateTableEntry(t.Context(), rq(&rulesv1.CreateTableEntryRequest{
				CampaignId: w.campaign, Body: &rulesv1.CreateTableEntryRequest_TableClass{TableClass: tableClass("Guarda do Vale", &rulesv1.TableFeature{
					NamePt: "Golpe do Vale", DescPt: []string{"Texto de teste."}, Effects: []*rulesv1.TableEffect{
						{Type: "hit_rider", ForcedMove: "push", ForcedMoveFt: 10, Line: spell},
						{Type: "extra_damage", Applies: "any_target", Value: "1", Line: weapon},
						{Type: "weapon_rule", Weapon: "any", AttackBonus: 1, Line: weapon},
					},
				})},
			}))).GetEntry().GetKey()
			keepOut(w, spell)
			must(w.master.table.ArchiveTableEntry(t.Context(), rq(&rulesv1.ArchiveTableEntryRequest{CampaignId: w.campaign, Key: weapon})))

			list := &rulesv1.ListTableEntriesRequest{CampaignId: w.campaign}
			read := func(p *person) string {
				r := p.call(rulesv1connect.TableContentServiceListTableEntriesProcedure, list)
				if !r.ok() || !strings.Contains(string(r.body), class) {
					t.Fatalf("%s: HTTP %d, want the entries with the class %s", p.name, r.status, class)
				}
				return string(r.body)
			}
			needles := []string{spell, weapon, "hit_rider", "extra_damage", "weapon_rule"}
			master := read(w.master)
			for _, n := range needles {
				if !strings.Contains(master, n) {
					t.Errorf("the master's entries do not have %q: the check proves nothing", n)
				}
			}
			for _, p := range []*person{w.ana, w.caio} {
				body := read(p)
				for _, n := range needles {
					if strings.Contains(body, n) {
						t.Errorf("%s: the entries have %q", p.name, n)
					}
				}
			}
		})
	}
}

func hiddenLineSpell(w *world) string {
	return must(w.master.table.CreateTableEntry(w.t.Context(), rq(&rulesv1.CreateTableEntryRequest{
		CampaignId: w.campaign, Body: &rulesv1.CreateTableEntryRequest_TableSpell{TableSpell: &rulesv1.TableSpell{
			NamePt: "Raio Guardado", Level: 1, SchoolKey: "school:evocation",
			CastingTime: &rulesv1.TableSpellCastingTime{Unit: rulesv1.CastingTimeUnit_CASTING_TIME_UNIT_ACTION, Amount: 1},
			Range:       &rulesv1.TableSpellRange{Kind: rulesv1.SpellRangeKind_SPELL_RANGE_KIND_RANGED, DistanceFt: 60},
			Duration:    &rulesv1.TableSpellDuration{Kind: rulesv1.SpellDurationKind_SPELL_DURATION_KIND_INSTANTANEOUS},
			Components:  &rulesv1.TableSpellComponents{Verbal: true},
			ClassKeys:   []string{"class:wizard"}, DescPt: []string{"Texto de teste."},
			Target: &rulesv1.TableSpellTarget{Kind: rulesv1.TableSpellTargetKind_TABLE_SPELL_TARGET_KIND_CREATURE},
			Attack: "ranged",
			Damage: []*rulesv1.TableSpellDamage{{DamageTypeKey: "damage-type:force", Dice: "3d6", PerSlotLevel: "1d6"}},
		}},
	}))).GetEntry().GetKey()
}

func hiddenLineWeapon(w *world) string {
	return must(w.master.table.CreateTableEntry(w.t.Context(), rq(&rulesv1.CreateTableEntryRequest{
		CampaignId: w.campaign, Body: &rulesv1.CreateTableEntryRequest_TableWeapon{TableWeapon: &rulesv1.TableWeapon{
			NamePt: "Lâmina Guardada", DescPt: []string{"Texto de teste."}, Category: rulesv1.WeaponCategory_WEAPON_CATEGORY_MARTIAL,
			Damage: "1d8", DamageType: "damage-type:slashing",
		}},
	}))).GetEntry().GetKey()
}
