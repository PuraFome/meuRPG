package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// A table's bonus on cantrips' damage on a cantrip made with a weapon: the fixed damage and the die each count once,
// on the cantrip's own part of the hit and never on the weapon's. These tests need the database. The names are invented.

// emberOptionFight is the cantrip's fight where Toren has a feat of each effect.
func emberOptionFight(t *testing.T, effects ...*rulesv1.TableEffect) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		a.createEmber(t, &rulesv1.TableSpellWeaponAttack{Hit: &rulesv1.TableSpellTierDamage{DamageTypeKey: "damage-type:thunder", PerTier: "1d8"}})
		a.toren = a.emberHero(t, a.caio, "Toren", 5)
		a.giveFeats(t, effects)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 16, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}, []string{rapier}, nil)
	})
	a.goblin = a.master.npc(t, a.campaignID, "Goblin", 40, 12)
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{3},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {10, 3}, "Brisa": {8, 8}},
	})
	return a, e
}

// giveFeats makes one table feat per effect and the master puts them on Toren's sheet.
func (a *armed) giveFeats(t *testing.T, effects []*rulesv1.TableEffect) {
	t.Helper()
	sheet := a.toren.GetSheet()
	for i, effect := range effects {
		res, err := a.master.table.CreateTableEntry(t.Context(), connect.NewRequest(&rulesv1.CreateTableEntryRequest{
			CampaignId: a.campaignID, Body: &rulesv1.CreateTableEntryRequest_TableFeat{TableFeat: &rulesv1.TableFeat{
				NamePt: []string{"Foco de Brasa", "Faísca Guardada"}[i], DescPt: []string{"Um dom de teste."}, Effects: []*rulesv1.TableEffect{effect},
			}},
		}))
		if err != nil {
			t.Fatalf("CreateTableEntry(feat) error = %v", err)
		}
		sheet.GetFull().FeatKeys = append(sheet.GetFull().GetFeatKeys(), res.Msg.GetEntry().GetKey())
	}
	res, err := a.master.characters.UpdateCharacter(t.Context(), connect.NewRequest(&charactersv1.UpdateCharacterRequest{
		CampaignId: a.campaignID, CharacterId: a.toren.GetId(), Revision: a.toren.GetRevision(), Name: a.toren.GetName(), Sheet: sheet,
	}))
	if err != nil {
		t.Fatalf("UpdateCharacter() error = %v", err)
	}
	a.toren = res.Msg.GetCharacter()
}

// The dagger's 1d4+3, the cantrip's 1d8 with 3 of the fixed option on it and 1d8 of the die: every die is a 2, and a critical
// hit doubles the dice and not the fixed damage.
func TestAnOptionsBonusIsOnceOnTheHitOfAWeaponCantrip(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		face   int32
		amount int32
	}{{"a hit", 15, 12}, {"a critical hit", 20, 18}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fixed := &rulesv1.TableEffect{Type: "spell_modifier", AppliesTo: rules.SpellAppliesCantrip, SpellChange: rules.SpellChangeBonusDamage, Value: "3"}
			a, e := emberOptionFight(t, fixed, dieEffect(""))
			a.mustAttack(t, a.caio, e, "Toren", emberKey+"@equipment:dagger", "Goblin", d20(tc.face))
			pending := a.mustOptions(t, a.caio, e, "Toren").GetPendingDamages()
			if len(pending) != 1 || pending[0].GetBonus() != 3 {
				t.Fatalf("pending damages = %v, want one with the dagger's bonus of 3 alone", pending)
			}
			wantEmberParts(t, pending[0].GetParts())
			a.h.roller.queue(2, 2, 2, 2, 2, 2)
			if got := a.mustDamage(t, a.caio, e, pending[0].GetId(), inAppDamage).GetPendingDamage(); got.GetAmount() != tc.amount {
				t.Errorf("amount = %d (parts %v, rolls %v), want %d", got.GetAmount(), got.GetParts(), got.GetPartRolls(), tc.amount)
			}
		})
	}
}

// wantEmberParts checks the cantrip's own part has the fixed damage and the die is of its type.
func wantEmberParts(t *testing.T, parts []*playv1.DamagePart) {
	t.Helper()
	own := slices.IndexFunc(parts, func(p *playv1.DamagePart) bool { return p.GetKey() == emberKey })
	die := slices.IndexFunc(parts, func(p *playv1.DamagePart) bool { return strings.HasPrefix(p.GetKey(), combat.ExtraCastDie) })
	if own < 0 || die < 0 || parts[own].GetFlat() != 3 || parts[die].GetDamageTypeKey() != "damage-type:thunder" {
		t.Errorf("parts = %v, want 3 fixed on the cantrip's part and a die of its type", parts)
	}
}

// A feat may give an extra damage and a bonus on cantrips: the extra damage's part has the feat's key, so on a cantrip
// made with a weapon, which takes both, the bonus has a key of its own.
func TestABonusOfAWeaponCantripHasItsOwnPartKey(t *testing.T) {
	t.Parallel()
	bonus := []rules.DamageBonus{{Key: "feat:foco", NamePT: "Foco de Brasa", Amount: 2, DamageType: "damage-type:fire"}}
	for weapon, want := range map[bool]string{true: "cantrip-bonus:feat:foco", false: "feat:foco"} {
		parts := cantripParts(link.Attack{Weapon: weapon, Bonuses: bonus}, nil)
		if len(parts) != 1 || parts[0].Key != want || parts[0].Source != "feat:foco" {
			t.Errorf("parts of weapon %t = %+v, want one with the key %s", weapon, parts, want)
		}
	}
}
