package play

import (
	"context"
	"sync/atomic"
	"testing"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The push or the pull a feature of the table offers on a hit (#869). The features are invented.

const featurePush = playv1.HitRiderChoice_HIT_RIDER_CHOICE_PUSH

// moveEffect is a hit_rider of each hit with a weapon or an unarmed strike.
func moveEffect(move string, ft int32, freq string) *rulesv1.TableEffect {
	return &rulesv1.TableEffect{Type: "hit_rider", ForcedMove: move, ForcedMoveFt: ft, Frequency: freq}
}

// riderRace creates the invented race whose trait has the effects; the answer is its key.
func riderRace(t *testing.T, a *armed, effects ...*rulesv1.TableEffect) string {
	t.Helper()
	res, err := a.master.table.CreateTableEntry(t.Context(), connect.NewRequest(&rulesv1.CreateTableEntryRequest{
		CampaignId: a.campaignID, Body: &rulesv1.CreateTableEntryRequest_TableRace{TableRace: &rulesv1.TableRace{
			NamePt: "Raça de Teste da Mesa", Size: "Medium", SpeedFt: 30, Languages: []string{"language:common"},
			Traits: []*rulesv1.TableFeature{fxTrait("Investida da Mesa", effects...)},
		}},
	}))
	if err != nil {
		t.Fatalf("CreateTableEntry(race) error = %v", err)
	}
	return res.Msg.GetEntry().GetKey()
}

// ridersFight is fxFight for a Ragna whose race has the effects.
func ridersFight(t *testing.T, effects ...*rulesv1.TableEffect) (*armed, *playv1.Encounter) {
	t.Helper()
	a := fxTable(t, fxTrait("Investida da Mesa", effects...))
	return a, fxFight(t, a)
}

// hitFoe has Ragna hit the target with the greataxe and roll the typed damage, which lands at once on an NPC.
func (a *armed) hitFoe(t *testing.T, e *playv1.Encounter, target string) *playv1.PendingDamage {
	t.Helper()
	pd := a.hitFor(t, a.caio, e, "Ragna", greataxe, target)
	return a.mustDamage(t, a.caio, e, pd.GetId(), typedDamage(2)).GetPendingDamage()
}

func (a *armed) featureOffers(t *testing.T, who *user) []*playv1.HitRiderOffer {
	t.Helper()
	return ridersOfKind(a.get(t, who), playv1.HitRiderKind_HIT_RIDER_KIND_FEATURE)
}

// oneFeatureOffer is the only offer of a feature who reads.
func (a *armed) oneFeatureOffer(t *testing.T, who *user) *playv1.HitRiderOffer {
	t.Helper()
	offers := a.featureOffers(t, who)
	if len(offers) != 1 {
		t.Fatalf("feature offers = %v, want one", offers)
	}
	return offers[0]
}

func (a *armed) useFeature(t *testing.T, u *user, e *playv1.Encounter, id string, choice playv1.HitRiderChoice, ft *int32) (*playv1.Encounter, error) {
	t.Helper()
	res, err := u.combat.UseHitRider(t.Context(), connect.NewRequest(&playv1.UseHitRiderRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), RiderId: id, Choice: choice, DistanceFt: ft, IdempotencyKey: newKey(),
	}))
	if err != nil {
		return nil, err
	}
	return res.Msg.GetEncounter(), nil
}

// squareOfLabel is where the master sees the combatant.
func (a *armed) squareOfLabel(t *testing.T, label string) [2]int32 {
	t.Helper()
	c := byLabel(t, a.get(t, a.master), label)
	return [2]int32{c.GetCol(), c.GetRow()}
}

// A creature's own rider and a feature's offer on one hit both open: a druid in a beast's form bites with a
// feature of her race that pushes on any hit.
func TestAFeaturesOfferAndACreaturesRiderOpenOnOneHit(t *testing.T) {
	t.Parallel()
	a := newArmedWith(t, func(a *armed) {
		race := riderRace(t, a, moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit))
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5,
			&rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}, []string{battleaxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt})
		a.bri = a.bia.caster(t, a.campaignID, "Sálvia", "class:druid", race, 5,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 12, Constitution: 14, Intelligence: 10, Wisdom: 16, Charisma: 8}, []string{staffKey}, nil, nil, nil)
	})
	a.mustAssume(t, a.bia, a.druid(), wolfCreature)
	e := a.banditFight(t, plan{players: map[string]int32{"Sálvia": 20, "Toren": 10, "Pensantus": 5}, theatre: true})

	a.land(t, e, a.hitFor(t, a.bia, e, "Sálvia", wolfRider.action, banditLabel).GetId())
	a.wantCreatureOffer(t, "Sálvia", banditLabel, wolfRider)
	a.oneFeatureOffer(t, a.master)
}

// An NPC with a sheet that has the feature opens the offer too, and the master alone reads and answers it.
func TestAnNPCsFeatureOfferIsTheMastersAlone(t *testing.T) {
	t.Parallel()
	var race string
	a := newArmedWith(t, func(a *armed) {
		race = riderRace(t, a, moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit))
		scores := &rulesv1.AbilityScores{Strength: 14, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}
		a.toren = a.caio.hero(t, a.campaignID, "Ragna", "class:fighter", "race:human", 5, scores, []string{greataxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, scores, nil, []string{fireBolt})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, scores, []string{rapier}, nil)
	})
	made, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: "Orla",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8},
			RaceKey:    race, Classes: []*charactersv1.ClassLevel{{ClassKey: "class:fighter", Level: 5}}, WeaponKeys: []string{greataxe},
			FeatureChoiceKeys: styleOf("class:fighter", 5, nil),
		}}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(Orla) error = %v", err)
	}
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: made.Msg.GetCharacter().GetId()}},
		npcRolls: []int{20},
		players:  map[string]int32{"Ragna": 10, "Pensantus": 5, "Brisa": 1},
		reveal:   []string{"Orla"},
		at:       map[string][2]int32{"Ragna": {3, 3}, "Orla": {4, 3}, "Pensantus": {10, 3}, "Brisa": {8, 8}},
	})
	pd := a.hitFor(t, a.master, e, "Orla", greataxe, "Ragna")
	a.mustDamage(t, a.master, e, pd.GetId(), typedDamage(2))
	if got := a.featureOffers(t, a.master); len(got) != 0 {
		t.Errorf("offers before the damage landed = %v, want none", got)
	}
	if _, err := a.settle(t, a.master, e, pd.GetId(), true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	offer := a.oneFeatureOffer(t, a.master)
	if offer.GetAttackerId() != a.id(t, "Orla") {
		t.Errorf("attacker = %s, want Orla", offer.GetAttackerId())
	}
	if got := a.featureOffers(t, a.caio); len(got) != 0 {
		t.Errorf("the target's player reads the offers %v, want none", got)
	}
	_, err = a.useFeature(t, a.caio, e, offer.GetId(), featurePush, nil)
	wantBlockedBy(t, "UseHitRider(the target's player)", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_HIT_RIDER_OVER)
	if _, err := a.useFeature(t, a.master, e, offer.GetId(), featurePush, nil); err != nil {
		t.Fatalf("UseHitRider(the master) error = %v", err)
	}
	if got := a.squareOfLabel(t, "Ragna"); got != [2]int32{1, 3} {
		t.Errorf("Ragna stands at %v, want (1, 3)", got)
	}
}

// A 5 ft push on the diagonal is one square, and the log says 5 ft.
func TestAFiveFootDiagonalPushIsFiveFeet(t *testing.T) {
	t.Parallel()
	a, e := ridersFight(t, moveEffect(rules.ForcedMovePush, 5, rules.ExtraDamageEachHit))
	a.put(t, "Goblin", 4, 4)
	a.hitFoe(t, e, "Goblin")
	if _, err := a.useFeature(t, a.caio, e, a.oneFeatureOffer(t, a.caio).GetId(), featurePush, nil); err != nil {
		t.Fatalf("UseHitRider() error = %v", err)
	}
	if got := a.squareOfLabel(t, "Goblin"); got != [2]int32{5, 5} {
		t.Errorf("the Goblin stands at %v, want (5, 5)", got)
	}
	if got := a.lastRiderLine(t).GetPushedFt(); got != 5 {
		t.Errorf("pushed_ft = %d, want 5", got)
	}
}

// countedSheets counts the reads of one character's sheet.
type countedSheets struct {
	CombatRoster
	id    string
	reads *atomic.Int32
}

func (c countedSheets) CombatSheet(ctx context.Context, tx pgx.Tx, campaignID, characterID string) (link.Sheet, error) {
	if characterID == c.id {
		c.reads.Add(1)
	}
	return c.CombatRoster.CombatSheet(ctx, tx, campaignID, characterID)
}

// An offer of a turn that is over is left out of the view before its attacker's sheet is read.
func TestAnOfferOfAPastTurnReadsNoSheet(t *testing.T) {
	t.Parallel()
	a, e := ridersFight(t, moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit))
	a.hitFoe(t, e, "Goblin")
	a.oneFeatureOffer(t, a.caio)
	a.mustEndTurn(t, a.caio, e)

	reads := &atomic.Int32{}
	a.h.svc.roster = countedSheets{CombatRoster: a.h.svc.roster, id: a.toren.GetId(), reads: reads}
	if got := a.featureOffers(t, a.caio); len(got) != 0 {
		t.Errorf("offers after the turn = %v, want none", got)
	}
	withRow := reads.Swap(0)
	if _, err := a.h.pool.Exec(t.Context(), `DELETE FROM hit_riders`); err != nil {
		t.Fatalf("delete the offers: %v", err)
	}
	a.get(t, a.caio)
	if without := reads.Load(); withRow != without {
		t.Errorf("sheet reads with the stale offer = %d, without it %d, want the same", withRow, without)
	}
}

// The reason of an extra damage of a weapon the players do not see names it to the master and to nobody else.
func TestTheReasonOfAHiddenLineNamesTheWeaponToTheMasterAlone(t *testing.T) {
	t.Parallel()
	const name = "Lâmina Zyxw"
	var weapon string
	a := newArmedWith(t, func(a *armed) {
		res, err := a.master.table.CreateTableEntry(t.Context(), connect.NewRequest(&rulesv1.CreateTableEntryRequest{
			CampaignId: a.campaignID, Body: &rulesv1.CreateTableEntryRequest_TableWeapon{TableWeapon: &rulesv1.TableWeapon{
				NamePt: name, Category: rulesv1.WeaponCategory_WEAPON_CATEGORY_MARTIAL, Damage: "1d8", DamageType: "damage-type:slashing",
			}},
		}))
		if err != nil {
			t.Fatalf("CreateTableEntry(weapon) error = %v", err)
		}
		weapon = res.Msg.GetEntry().GetKey()
		race := riderRace(t, a, &rulesv1.TableEffect{Type: "extra_damage", Applies: rules.ExtraDamageAnyTarget, Value: "1", Line: weapon})
		scores := &rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}
		a.toren = a.caio.hero(t, a.campaignID, "Ragna", "class:fighter", race, 5, scores, []string{greataxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, scores, nil, []string{fireBolt})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, scores, []string{rapier}, nil)
	})
	if _, err := a.master.table.ArchiveTableEntry(t.Context(), connect.NewRequest(&rulesv1.ArchiveTableEntryRequest{CampaignId: a.campaignID, Key: weapon})); err != nil {
		t.Fatalf("ArchiveTableEntry() error = %v", err)
	}
	e := fxFight(t, a)
	reasons := func(p *playv1.PendingDamage) (out []string) {
		for _, part := range p.GetParts() {
			if part.GetReasonPt() != "" {
				out = append(out, part.GetReasonPt())
			}
		}
		return out
	}
	pd := a.hitFor(t, a.caio, e, "Ragna", greataxe, "Goblin")
	if got := reasons(pd); len(got) != 1 || got[0] != "Não vale para este ataque" {
		t.Errorf("the player reads the reasons %v, want the one with no name", got)
	}
	var master []string
	for _, p := range a.mustOptions(t, a.master, e, "Ragna").GetPendingDamages() {
		master = append(master, reasons(p)...)
	}
	if len(master) != 1 || master[0] != "Só vale com "+name {
		t.Errorf("the master reads the reasons %v, want the weapon named", master)
	}
}
