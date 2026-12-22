package characters

import (
	"testing"

	"github.com/jackc/pgx/v5"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/campaignpackage"
	"github.com/PuraFome/meuRPG/backend/internal/platform/db"
)

// wantItemPart fails unless the character keeps Strength +4 from an item and derives it
// apart from its own score.
func wantItemPart(t *testing.T, what string, c *charactersv1.Character) {
	t.Helper()
	if got := itemPart(t, c.GetSheet()).GetStrength(); got != 4 {
		t.Errorf("%s: the item's part of Strength = %d, want 4", what, got)
	}
	str := c.GetDerived().GetAbilities()[0]
	if own, item := ownAndItem(t, str); item != 4 || int64(str.GetScore()) != own+4 {
		t.Errorf("%s: Strength = own %d + item %d = %d, want the item's 4 on top", what, own, item, str.GetScore())
	}
}

// pensantusWithItem is Pensantus with an item that gives Strength +4.
func pensantusWithItem(t *testing.T) *charactersv1.CharacterSheet {
	t.Helper()
	s := pensantusSheet()
	setItemPart(t, s, &rulesv1.AbilityScores{Strength: 4})
	return s
}

func TestTheItemsPartIsSavedAndRead(t *testing.T) {
	t.Parallel()
	tb := newChoiceTable(t)
	c := tb.ana.create(t, tb.campaign, charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, "Pensantus", pensantusWithItem(t))
	wantItemPart(t, "created", c)
	wantItemPart(t, "read", tb.ana.get(t, tb.campaign, c.GetId()))
	saved, err := tb.ana.update(t, c, c.GetName(), c.GetSheet())
	if err != nil {
		t.Fatalf("UpdateCharacter() error = %v", err)
	}
	wantItemPart(t, "saved again", saved)
}

// The paths that write part of a stored sheet keep the rest of it.
func TestStowingAWeaponKeepsTheItemsPart(t *testing.T) {
	t.Parallel()
	tb := newChoiceTable(t)
	c := tb.ana.create(t, tb.campaign, charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, "Pensantus", pensantusWithItem(t))
	if _, err := setEquipped(tb.ana, c, "equipment:quarterstaff", false); err != nil {
		t.Fatalf("SetEquipped() error = %v", err)
	}
	wantItemPart(t, "after SetEquipped", tb.ana.get(t, tb.campaign, c.GetId()))
}

func TestALevelUpKeepsTheItemsPart(t *testing.T) {
	t.Parallel()
	tb := newLevelUpTable(t, 2700)
	sheet := tb.pc.GetSheet()
	setItemPart(t, sheet, &rulesv1.AbilityScores{Strength: 4})
	edited, err := tb.master.update(t, tb.pc, tb.pc.GetName(), sheet)
	if err != nil {
		t.Fatalf("the master gives the item: %v", err)
	}
	up, err := tb.levelUp(tb.owner, edited, pensantusLevelUp())
	if err != nil {
		t.Fatalf("LevelUpCharacter() error = %v", err)
	}
	wantItemPart(t, "after the level", up)
	wantItemPart(t, "read after the level", tb.owner.get(t, tb.campaign, up.GetId()))
}

// A player's character and an NPC keep the item's part through the campaign package.
func TestAPackageKeepsTheItemsPart(t *testing.T) {
	t.Parallel()
	tb := newChoiceTable(t)
	m, ctx := tb.master, t.Context()
	tb.ana.create(t, tb.campaign, charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, "Pensantus", pensantusWithItem(t))
	m.create(t, tb.campaign, charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, "Ogro", pensantusWithItem(t))

	part := tb.h.svc.PackagePart()
	snap := campaignpackage.NewSnapshot(tb.campaign)
	if err := db.InTx(ctx, tb.h.pool, func(tx pgx.Tx) error { return part.Export(ctx, tx, tb.campaign, snap) }); err != nil {
		t.Fatalf("Export() error = %v", err)
	}
	in := campaignpackage.NewImport(packagePartOpen(t, packagePartSnapshotEntries(t, snap)), tb.h.newCampaign(m, "Destino"), m.id, false, nil)
	if err := part.Stage(ctx, in); err != nil || len(in.Problems.List) != 0 {
		t.Fatalf("Stage() = %v, problems %v", err, in.Problems.List)
	}
	if err := db.InTx(ctx, tb.h.pool, func(tx pgx.Tx) error { return part.Apply(ctx, tx, in) }); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	for _, name := range []string{"Pensantus", "Ogro"} {
		var doc []byte
		if err := tb.h.pool.QueryRow(ctx, `SELECT sheet FROM characters WHERE campaign_id = $1 AND name = $2`, in.CampaignID, name).Scan(&doc); err != nil {
			t.Fatalf("read the imported %s: %v", name, err)
		}
		sheet, err := loadSheet(name, doc)
		if err != nil {
			t.Fatal(err)
		}
		if got := itemPart(t, sheet).GetStrength(); got != 4 {
			t.Errorf("the imported %s: the item's part of Strength = %d, want 4", name, got)
		}
	}
}

// RN-24: with a method, what a player places by hand, in the manual bonuses and in the
// item's part together, is held to what the race and the improvements allow. A part below
// zero gives no points back. The master's save is free.
func TestRN24_TheItemsPartCountsWithTheManualBonuses(t *testing.T) {
	t.Parallel()
	_, master, players, campaign, _ := newAbilityTable(t)
	const extra = charactersv1.AbilityScoresRefusalReason_ABILITY_SCORES_REFUSAL_REASON_EXTRA_BONUSES
	// A gnome wizard 4 may place the 2 points of one improvement.
	with := func(manual, item *rulesv1.AbilityScores) *charactersv1.CharacterSheet {
		s := scoresSheet(15, 14, 13, 12, 10, 8)
		s.GetFull().Classes[0].Level = 4
		s.GetFull().CantripKeys = append(s.GetFull().CantripKeys, "spell:mage-hand")
		s.GetFull().ExtraAbilityBonuses = manual
		setItemPart(t, s, item)
		return s
	}
	cases := []struct {
		name         string
		manual, item *rulesv1.AbilityScores
		refused      bool
	}{
		{"1 by hand and 1 of an item", &rulesv1.AbilityScores{Strength: 1}, &rulesv1.AbilityScores{Dexterity: 1}, false},
		{"2 by hand and 1 of an item", &rulesv1.AbilityScores{Strength: 2}, &rulesv1.AbilityScores{Dexterity: 1}, true},
		{"3 of an item", nil, &rulesv1.AbilityScores{Strength: 3}, true},
		{"a manual penalty gives nothing back", &rulesv1.AbilityScores{Wisdom: -2}, &rulesv1.AbilityScores{Strength: 3}, true},
		{"an item's penalty gives nothing back", &rulesv1.AbilityScores{Strength: 3}, &rulesv1.AbilityScores{Wisdom: -2}, true},
	}
	for i, tc := range cases {
		c, err := players[i%len(players)].createWith(campaign, mStd, with(tc.manual, tc.item))
		if tc.refused {
			if r := abilityRefusal(t, tc.name, err); r.GetReason() != extra {
				t.Errorf("%s: refusal = %v, want EXTRA_BONUSES", tc.name, r)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		// The draft edit of the player is held too; the master's is free.
		more := c.GetSheet()
		setItemPart(t, more, &rulesv1.AbilityScores{Strength: 10})
		_, err = players[i%len(players)].update(t, c, c.GetName(), more)
		if r := abilityRefusal(t, "a draft edit with an item of 10", err); r.GetReason() != extra {
			t.Errorf("a draft edit: refusal = %v, want EXTRA_BONUSES", r)
		}
		if _, err := master.update(t, c, c.GetName(), more); err != nil {
			t.Errorf("the master's save: %v", err)
		}
	}
}
