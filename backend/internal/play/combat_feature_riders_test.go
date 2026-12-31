package play

import (
	"context"
	"strings"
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

// featureNPC is Orla, an enemy with a full sheet of the race, a greataxe and two attacks.
func (a *armed) featureNPC(t *testing.T, race string) *charactersv1.Character {
	t.Helper()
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
	return made.Msg.GetCharacter()
}

// npcFeatureHit is a fight where Orla, an enemy whose sheet has the feature, hit Ragna and the damage landed.
func npcFeatureHit(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	return npcFeatureHitAfter(t, nil)
}

// npcFeatureHitAfter is npcFeatureHit with something done to the fight before Orla attacks.
func npcFeatureHitAfter(t *testing.T, before func(a *armed, e *playv1.Encounter)) (*armed, *playv1.Encounter) {
	t.Helper()
	var race string
	a := newArmedWith(t, func(a *armed) {
		race = riderRace(t, a, moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit))
		scores := &rulesv1.AbilityScores{Strength: 14, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}
		a.toren = a.caio.hero(t, a.campaignID, "Ragna", "class:fighter", "race:human", 5, scores, []string{greataxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, scores, nil, []string{fireBolt})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, scores, []string{rapier}, nil)
	})
	orla := a.featureNPC(t, race)
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: orla.GetId()}},
		npcRolls: []int{20},
		players:  map[string]int32{"Ragna": 10, "Pensantus": 5, "Brisa": 1},
		reveal:   []string{"Orla"},
		at:       map[string][2]int32{"Ragna": {3, 3}, "Orla": {4, 3}, "Pensantus": {10, 3}, "Brisa": {8, 8}},
	})
	if before != nil {
		before(a, e)
	}
	hidden := byLabel(t, a.get(t, a.master), "Orla").GetHidden() // a hidden Orla's attack takes two d20
	res := a.mustAttack(t, a.master, e, "Orla", greataxe, "Ragna", rolledOnHidden(hidden, 19))
	wantHit(t, greataxe, res, hit)
	pd := res.GetPendingDamage()
	a.mustDamage(t, a.master, e, pd.GetId(), typedDamage(2))
	if got := a.featureOffers(t, a.master); len(got) != 0 {
		t.Errorf("offers before the damage landed = %v, want none", got)
	}
	if _, err := a.settle(t, a.master, e, pd.GetId(), true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	return a, e
}

// An NPC with a sheet that has the feature opens the offer too, and the master alone reads and answers it.
func TestAnNPCsFeatureOfferIsTheMastersAlone(t *testing.T) {
	t.Parallel()
	a, e := npcFeatureHit(t)
	offer := a.oneFeatureOffer(t, a.master)
	if offer.GetAttackerId() != a.id(t, "Orla") {
		t.Errorf("attacker = %s, want Orla", offer.GetAttackerId())
	}
	if got := a.featureOffers(t, a.caio); len(got) != 0 {
		t.Errorf("the target's player reads the offers %v, want none", got)
	}
	if got := a.featureOffers(t, a.ana); len(got) != 0 {
		t.Errorf("another player reads the offers %v, want none", got)
	}
	_, err := a.useFeature(t, a.caio, e, offer.GetId(), featurePush, nil)
	wantBlockedBy(t, "UseHitRider(the target's player)", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_HIT_RIDER_OVER)
	if _, err := a.useFeature(t, a.master, e, offer.GetId(), featurePush, nil); err != nil {
		t.Fatalf("UseHitRider(the master) error = %v", err)
	}
	if got := a.squareOfLabel(t, "Ragna"); got != [2]int32{1, 3} {
		t.Errorf("Ragna stands at %v, want (1, 3)", got)
	}
	// The applied push is seen, so its line is everybody's, without the name of the NPC's feature.
	for _, who := range []*user{a.caio, a.ana} {
		if line := a.lastRiderLineOf(t, who); line.GetSourceNamePt() != "" || line.GetPushedFt() != 10 {
			t.Errorf("a player's line = %v, want the move and no name", line)
		}
	}
	if seen := asJSONAny(t, a.mustGetScreen(t)); strings.Contains(seen, "Investida") {
		t.Errorf("the table screen names the feature: %s", seen)
	}
}

// An NPC's offer the master dismisses is the master's alone: no player reads a line, a change of the log or the
// feature, nor does the table screen (#869).
func TestAnNPCsDismissedFeatureOfferIsTheMastersAlone(t *testing.T) {
	t.Parallel()
	a, e := npcFeatureHit(t)
	id := a.oneFeatureOffer(t, a.master).GetId()
	players := []*user{a.caio, a.ana, a.bia}
	before := map[*user]string{}
	seqs := map[*user]int64{}
	for _, who := range players {
		res := a.log(t, who, e)
		before[who], seqs[who] = asJSONAny(t, res), res.GetLastSeq()
	}
	screen := asJSONAny(t, a.mustGetScreen(t))
	if _, err := a.useFeature(t, a.master, e, id, featureDecline, nil); err != nil {
		t.Fatalf("UseHitRider(dismiss) error = %v", err)
	}
	if line := a.lastRiderLine(t); line.GetResult() != playv1.HitRiderLogResult_HIT_RIDER_LOG_RESULT_DECLINED {
		t.Fatalf("the master's line = %v, want the refusal", line)
	}
	for _, who := range players {
		if got := asJSONAny(t, a.log(t, who, e)); got != before[who] {
			t.Errorf("a player's log changed:\n%s\n%s", before[who], got)
		}
		res, err := who.combat.ListCombatLog(t.Context(), connect.NewRequest(&playv1.ListCombatLogRequest{CampaignId: a.campaignID, EncounterId: e.GetId(), SinceSeq: seqs[who]}))
		if err != nil {
			t.Fatalf("ListCombatLog(since) error = %v", err)
		}
		if n := len(res.Msg.GetRounds()); n != 0 {
			t.Errorf("a player's delta has %d rounds, want none", n)
		}
	}
	if got := asJSONAny(t, a.mustGetScreen(t)); got != screen {
		t.Errorf("the table screen changed:\n%s\n%s", screen, got)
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

// ---- the whole flow ----

const (
	featurePull    = playv1.HitRiderChoice_HIT_RIDER_CHOICE_PULL
	featureDecline = playv1.HitRiderChoice_HIT_RIDER_CHOICE_DECLINE
)

func five(n int32) *int32 { return &n }

// sturdyFight is ridersFight against a Goblin that survives several hits, with the fight started by the caller's plan.
func sturdyFight(t *testing.T, effects ...*rulesv1.TableEffect) *armed {
	t.Helper()
	a := fxTable(t, fxTrait("Investida da Mesa", effects...))
	a.goblin = a.master.npc(t, a.campaignID, "Goblin", 60, 12)
	return a
}

// sturdyPlan is Ragna first at (3, 3) and the Goblin at the column of the row 3.
func sturdyPlan(a *armed, goblinCol int32) plan {
	return plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{3},
		players:  map[string]int32{"Ragna": 18, "Pensantus": 10, "Brisa": 1},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Ragna": {3, 3}, "Goblin": {goblinCol, 3}, "Pensantus": {10, 8}, "Brisa": {12, 8}},
	}
}

// wantRiderOver checks the one refusal of an offer that is not the caller's to answer.
func wantRiderOver(t *testing.T, what string, err error) {
	t.Helper()
	wantBlockedBy(t, what, err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_HIT_RIDER_OVER)
}

// answerFeature answers the first offer the attacker's player reads.
func (a *armed) answerFeature(t *testing.T, e *playv1.Encounter, choice playv1.HitRiderChoice, ft *int32) {
	t.Helper()
	if _, err := a.useFeature(t, a.caio, e, a.featureOffers(t, a.caio)[0].GetId(), choice, ft); err != nil {
		t.Fatalf("UseHitRider() error = %v", err)
	}
}

// No offer on a miss, a target the damage took down, one hidden from the attacker's player or one of its own side.
func TestNoFeatureOfferWhereTheHitDoesNotAllowOne(t *testing.T) {
	t.Parallel()
	push := moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit)
	t.Run("a miss", func(t *testing.T) {
		t.Parallel()
		a, e := ridersFight(t, push)
		a.mustAttack(t, a.caio, e, "Ragna", greataxe, "Goblin", d20(1))
		if got := a.featureOffers(t, a.master); len(got) != 0 {
			t.Errorf("offers = %v, want none", got)
		}
	})
	t.Run("a target taken down", func(t *testing.T) {
		t.Parallel()
		a, e := ridersFight(t, push)
		pd := a.hitFor(t, a.caio, e, "Ragna", greataxe, "Goblin")
		a.mustDamage(t, a.caio, e, pd.GetId(), typedDamage(12))
		if got := a.featureOffers(t, a.master); len(got) != 0 {
			t.Errorf("offers = %v, want none", got)
		}
	})
	t.Run("a target hidden before the damage", func(t *testing.T) {
		t.Parallel()
		a, e := ridersFight(t, push)
		pd := a.hitFor(t, a.caio, e, "Ragna", greataxe, "Goblin")
		if _, err := a.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
			CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(), Hidden: true,
		})); err != nil {
			t.Fatalf("SetCombatantHidden() error = %v", err)
		}
		a.mustDamage(t, a.master, e, pd.GetId(), typedDamage(1))
		if got := a.featureOffers(t, a.master); len(got) != 0 {
			t.Errorf("offers = %v, want none", got)
		}
	})
	t.Run("a target of the attacker's side", func(t *testing.T) {
		t.Parallel()
		a, e := ridersFight(t, push)
		if _, err := a.master.combat.SetCombatantSide(t.Context(), connect.NewRequest(&playv1.SetCombatantSideRequest{
			CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(),
			Side: playv1.CombatantSide_COMBATANT_SIDE_PARTY,
		})); err != nil {
			t.Fatalf("SetCombatantSide() error = %v", err)
		}
		pd := a.hitFor(t, a.master, e, "Ragna", greataxe, "Goblin")
		a.mustDamage(t, a.master, e, pd.GetId(), typedDamage(1))
		if got := a.featureOffers(t, a.master); len(got) != 0 {
			t.Errorf("offers = %v, want none", got)
		}
	})
}

// The push and the pull move the whole length or a shorter one, and the master may answer for the player.
func TestAFeatureMovesTheWholeLengthOrLess(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		move   string
		col    int32 // the Goblin's
		ft     *int32
		want   int32
		pushed int32
		master bool
	}{
		"push whole":   {move: rules.ForcedMovePush, col: 4, want: 6, pushed: 10},
		"push shorter": {move: rules.ForcedMovePush, col: 4, ft: five(5), want: 5, pushed: 5},
		"push by hand": {move: rules.ForcedMovePush, col: 4, want: 6, pushed: 10, master: true},
		"pull whole":   {move: rules.ForcedMovePull, col: 8, want: 6, pushed: 10},
		"pull shorter": {move: rules.ForcedMovePull, col: 8, ft: five(5), want: 7, pushed: 5},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := sturdyFight(t, moveEffect(tc.move, 10, rules.ExtraDamageEachHit))
			e := a.start(t, sturdyPlan(a, tc.col))
			a.hitAndMoveTheGoblin(t, e, tc.move, tc.master, tc.ft)
			if got := a.squareOfLabel(t, "Goblin"); got != [2]int32{tc.want, 3} {
				t.Errorf("the Goblin stands at %v, want (%d, 3)", got, tc.want)
			}
			line := a.lastRiderLine(t)
			if line.GetPushedFt() != tc.pushed || line.GetPulled() != (tc.move == rules.ForcedMovePull) || line.GetSourceNamePt() == "" {
				t.Errorf("line = %v, want %d ft", line, tc.pushed)
			}
		})
	}
}

// hitAndMoveTheGoblin is Ragna's hit, with the weapon that reaches for the move, and the answer by her player or by the
// master.
func (a *armed) hitAndMoveTheGoblin(t *testing.T, e *playv1.Encounter, move string, byMaster bool, ft *int32) {
	t.Helper()
	weapon, choice := greataxe, featurePush
	if move == rules.ForcedMovePull {
		weapon, choice = shortbowKey, featurePull
	}
	pd := a.hitFor(t, a.caio, e, "Ragna", weapon, "Goblin")
	a.mustDamage(t, a.caio, e, pd.GetId(), typedDamage(1))
	who := a.caio
	if byMaster {
		who = a.master
	}
	if _, err := a.useFeature(t, who, e, a.oneFeatureOffer(t, who).GetId(), choice, ft); err != nil {
		t.Fatalf("UseHitRider() error = %v", err)
	}
}

// A creature in the way stops the push; a hidden one does too and no player reads its name; a rider of a mount is not
// moved (the next test); with no map nobody moves and the line says so.
func TestAFeaturesPushThatCannotGoThrough(t *testing.T) {
	t.Parallel()
	push := moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit)
	hit := func(t *testing.T, a *armed, e *playv1.Encounter) *playv1.CombatLogHitRider {
		t.Helper()
		a.hitFoe(t, e, "Goblin")
		a.answerFeature(t, e, featurePush, nil)
		return a.lastRiderLine(t)
	}
	t.Run("a creature", func(t *testing.T) {
		t.Parallel()
		a := sturdyFight(t, push)
		p := sturdyPlan(a, 4)
		p.at["Brisa"] = [2]int32{6, 3}
		e := a.start(t, p)
		line := hit(t, a, e)
		if got := a.squareOfLabel(t, "Goblin"); got != [2]int32{5, 3} || line.GetPushedFt() != 5 || !line.GetPushStopped() {
			t.Errorf("the Goblin stands at %v, line %v; want (5, 3) and stopped at 5 ft", got, line)
		}
	})
	t.Run("a hidden creature", func(t *testing.T) {
		t.Parallel()
		a := sturdyFight(t, push)
		p := sturdyPlan(a, 4)
		p.npcs = append(p.npcs, &playv1.Participant{CharacterId: a.capitao.GetId()})
		p.npcRolls = []int{3, 2}
		p.at["Capitão Goblin"] = [2]int32{6, 3}
		e := a.start(t, p)
		hit(t, a, e)
		if got := a.squareOfLabel(t, "Goblin"); got != [2]int32{5, 3} {
			t.Errorf("the Goblin stands at %v, want (5, 3)", got)
		}
		if seen := asJSONAny(t, a.get(t, a.caio)) + asJSONAny(t, a.log(t, a.caio, a.get(t, a.caio))); strings.Contains(seen, "Capitão") {
			t.Errorf("a player reads the hidden creature: %s", seen)
		}
	})
	t.Run("no map", func(t *testing.T) {
		t.Parallel()
		a := sturdyFight(t, push)
		p := sturdyPlan(a, 4)
		p.theatre, p.at = true, nil
		e := a.start(t, p)
		if line := hit(t, a, e); !line.GetPushNoMap() || line.GetPushedFt() != 0 {
			t.Errorf("line = %v, want the move left to the table", line)
		}
	})
}

// A rider of a mount is not moved by the push.
func TestAFeaturesPushDoesNotMoveARider(t *testing.T) {
	t.Parallel()
	a := sturdyFight(t, moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit))
	p := sturdyPlan(a, 4)
	e := a.start(t, p)
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE combatants SET mounted_on_id = $1 WHERE id = $2`, a.id(t, "Brisa"), a.id(t, "Goblin")); err != nil {
		t.Fatalf("mount the Goblin: %v", err)
	}
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE combatants SET grid_col = 4, grid_row = 3 WHERE id = $1`, a.id(t, "Brisa")); err != nil {
		t.Fatalf("put the mount under the Goblin: %v", err)
	}
	a.hitFoe(t, e, "Goblin")
	a.answerFeature(t, e, featurePush, nil)
	line := a.lastRiderLine(t)
	if got := a.squareOfLabel(t, "Goblin"); got != [2]int32{4, 3} || line.GetPushedFt() != 0 {
		t.Errorf("the Goblin stands at %v, line %v; want it not moved", got, line)
	}
}

// A wall stops the push: the cave's east wall is at column 23.
func TestAFeaturesPushStopsBeforeAWall(t *testing.T) {
	t.Parallel()
	c := newCaveFrom(t, func(a *armed) {
		race := riderRace(t, a, moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit))
		scores := &rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}
		a.toren = a.caio.hero(t, a.campaignID, "Ragna", "class:fighter", race, 5, scores, []string{greataxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, scores, nil, []string{fireBolt})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, scores, []string{rapier}, nil)
	})
	e := c.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: c.goblins.GetId()}},
		npcRolls: []int{2},
		players:  map[string]int32{"Ragna": 18, "Pensantus": 10, "Brisa": 1},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Ragna": {20, 6}, "Goblin": {21, 6}, "Pensantus": {5, 8}, "Brisa": {4, 7}},
	})
	c.hitFoe(t, e, "Goblin")
	c.answerFeature(t, e, featurePush, nil)
	if got, line := c.squareOfLabel(t, "Goblin"), c.lastRiderLine(t); got != [2]int32{22, 6} || line.GetPushedFt() != 5 || !line.GetPushStopped() {
		t.Errorf("the Goblin stands at %v, line %v; want (22, 6), stopped at 5 ft", got, line)
	}
}

// Each hit keeps its own offer; once a turn closes the others when one is applied; "Dispensar" moves nobody and
// spends nothing.
func TestAFeaturesFrequencyAndRefusal(t *testing.T) {
	t.Parallel()
	for _, freq := range []string{rules.ExtraDamageEachHit, rules.ExtraDamageOncePerTurn} {
		t.Run(freq, func(t *testing.T) {
			t.Parallel()
			refusalLeavesTheOtherOffer(t, freq)
		})
	}
	t.Run("an applied once a turn closes the other", func(t *testing.T) {
		t.Parallel()
		appliedOnceATurnClosesTheOther(t)
	})
}

// twoPushHits is two hits of Ragna's on the Goblin, each with a push of 5 ft of the frequency.
func twoPushHits(t *testing.T, freq string) (*armed, *playv1.Encounter) {
	t.Helper()
	a := sturdyFight(t, moveEffect(rules.ForcedMovePush, 5, freq))
	e := a.start(t, sturdyPlan(a, 4))
	a.hitFoe(t, e, "Goblin")
	a.hitFoe(t, e, "Goblin")
	return a, e
}

// refusalLeavesTheOtherOffer dismisses the first of two offers, which moves nobody, and applies the other.
func refusalLeavesTheOtherOffer(t *testing.T, freq string) {
	t.Helper()
	a, e := twoPushHits(t, freq)
	offers := a.featureOffers(t, a.caio)
	if len(offers) != 2 || offers[0].GetHitNumber() != 1 || offers[1].GetHitNumber() != 2 {
		t.Fatalf("offers = %v, want two, numbered", offers)
	}
	if _, err := a.useFeature(t, a.caio, e, offers[0].GetId(), featureDecline, nil); err != nil {
		t.Fatalf("decline: %v", err)
	}
	if got := a.squareOfLabel(t, "Goblin"); got != [2]int32{4, 3} {
		t.Errorf("after a refusal the Goblin stands at %v", got)
	}
	if got := a.featureOffers(t, a.caio); len(got) != 1 {
		t.Fatalf("offers after a refusal = %v, want the other", got)
	}
	a.answerFeature(t, e, featurePush, nil)
	if got := a.featureOffers(t, a.caio); len(got) != 0 {
		t.Errorf("offers = %v, want none", got)
	}
}

// appliedOnceATurnClosesTheOther applies one of two offers once a turn: the other is closed and refused.
func appliedOnceATurnClosesTheOther(t *testing.T) {
	t.Helper()
	a, e := twoPushHits(t, rules.ExtraDamageOncePerTurn)
	offers := a.featureOffers(t, a.caio)
	if _, err := a.useFeature(t, a.caio, e, offers[0].GetId(), featurePush, nil); err != nil {
		t.Fatalf("UseHitRider() error = %v", err)
	}
	if got := a.featureOffers(t, a.caio); len(got) != 0 {
		t.Errorf("offers = %v, want the other closed", got)
	}
	_, err := a.useFeature(t, a.caio, e, offers[1].GetId(), featurePush, nil)
	wantRiderOver(t, "the closed offer", err)
}

// A bad distance is refused and moves nobody; another player, an offer that does not exist and a late answer get the
// same refusal.
func TestAFeatureAnswerThatIsRefused(t *testing.T) {
	t.Parallel()
	a := sturdyFight(t, moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit))
	e := a.start(t, sturdyPlan(a, 4))
	a.hitFoe(t, e, "Goblin")
	id := a.oneFeatureOffer(t, a.caio).GetId()
	for _, ft := range []int32{0, 7, 20} {
		_, err := a.useFeature(t, a.caio, e, id, featurePush, &ft)
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("distance %d: error = %v, want invalid_argument", ft, err)
		}
	}
	_, err := a.useFeature(t, a.ana, e, id, featurePush, nil)
	wantRiderOver(t, "another player", err)
	_, err = a.useFeature(t, a.caio, e, newKey(), featurePush, nil)
	wantRiderOver(t, "an offer that does not exist", err)
	a.mustEndTurn(t, a.caio, e)
	_, err = a.useFeature(t, a.caio, e, id, featurePush, nil)
	wantRiderOver(t, "a late answer", err)
	if got := a.squareOfLabel(t, "Goblin"); got != [2]int32{4, 3} {
		t.Errorf("the Goblin stands at %v, want (4, 3)", got)
	}
}

// saveEffect is a push that asks a Strength save of the target.
func saveEffect() *rulesv1.TableEffect {
	e := moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit)
	e.SaveAbility, e.Ability = "str", "str"
	return e
}

// The target saves or fails after the answer; no player reads its roll.
func TestAFeaturesSave(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		d20    int
		result playv1.HitRiderLogResult
		col    int32
	}{
		"failed": {1, playv1.HitRiderLogResult_HIT_RIDER_LOG_RESULT_FAILED, 6},
		"passed": {20, playv1.HitRiderLogResult_HIT_RIDER_LOG_RESULT_SAVED, 4},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := sturdyFight(t, saveEffect())
			e := a.start(t, sturdyPlan(a, 4))
			a.hitFoe(t, e, "Goblin")
			a.h.roller.queue(tc.d20)
			a.answerFeature(t, e, featurePush, nil)
			if got := a.squareOfLabel(t, "Goblin"); got != [2]int32{tc.col, 3} {
				t.Errorf("the Goblin stands at %v, want column %d", got, tc.col)
			}
			if line := a.lastRiderLine(t); line.GetResult() != tc.result || !line.GetNumbers() || line.GetDc() != 14 {
				t.Errorf("the master's line = %v, want %v against DC 14", line, tc.result)
			}
			if line := a.lastRiderLineOf(t, a.caio); line.GetNumbers() || line.GetD20() != 0 || line.GetSaveTotal() != 0 {
				t.Errorf("the attacker's player reads the roll: %v", line)
			}
		})
	}
}

// A creature with Legendary Resistance holds the answer for the master, who turns the failed save into a success.
func TestAFeaturesSaveAgainstLegendaryResistance(t *testing.T) {
	t.Parallel()
	a := sturdyFight(t, saveEffect())
	p := sturdyPlan(a, 8)
	p.setup, p.at = true, nil
	e := a.start(t, p)
	a.h.roller.queue(1)
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Name, r.Hidden = adultRedDragon, 1, "Draco", new(false)
	})
	a.begin(t, a.get(t, a.master))
	a.put(t, "Ragna", 3, 3)
	a.put(t, "Draco", 4, 3)
	a.put(t, "Goblin", 3, 8)
	e = a.get(t, a.master)
	pd := a.mustAttack(t, a.caio, e, "Ragna", greataxe, "Draco", d20(20)).GetPendingDamage()
	a.mustDamage(t, a.caio, e, pd.GetId(), typedDamage(2))
	a.h.roller.queue(1, 1, 1)
	a.answerFeature(t, e, featurePush, nil)
	w := a.windowOf(t, a.master, resistKind)
	if w == nil {
		t.Fatalf("the master's windows = %v, want the Legendary Resistance window", a.windows(t, a.master))
	}
	if _, err := a.resistUse(t, a.master, e, w, "Draco"); err != nil {
		t.Fatalf("AnswerReaction() error = %v", err)
	}
	if line := a.lastRiderLine(t); line.GetResult() != playv1.HitRiderLogResult_HIT_RIDER_LOG_RESULT_SAVED || !line.GetResisted() {
		t.Errorf("the master's line = %v, want a save the trait made a success", line)
	}
	if got := a.squareOfLabel(t, "Draco"); got != [2]int32{4, 3} {
		t.Errorf("Draco stands at %v, want (4, 3)", got)
	}
}

// Two effects of one hit are read in one order, hit after hit: a card's rows do not change places in the hand of who
// answers them.
func TestTheEffectsOfAHitKeepTheirOrder(t *testing.T) {
	t.Parallel()
	a := sturdyFight(t, moveEffect(rules.ForcedMovePush, 5, rules.ExtraDamageEachHit), moveEffect(rules.ForcedMovePull, 5, rules.ExtraDamageEachHit))
	e := a.start(t, sturdyPlan(a, 4))
	const hits = 8
	for i := range hits {
		a.hitFoe(t, e, "Goblin")
		if i%2 == 1 { // the Attack action makes two attacks: Ragna gets the action back
			if _, err := a.h.pool.Exec(t.Context(), `UPDATE combatants SET attacks_made = 0, action_used = false WHERE id = $1`, a.id(t, "Ragna")); err != nil {
				t.Fatalf("give the attacks back: %v", err)
			}
		}
	}
	offers := a.featureOffers(t, a.caio)
	if len(offers) != 2*hits {
		t.Fatalf("%d offers, want two for each of the %d hits", len(offers), hits)
	}
	first := offers[0].GetChoice()
	for i := 0; i < len(offers); i += 2 {
		if offers[i].GetHitId() != offers[i+1].GetHitId() || offers[i].GetChoice() != first {
			t.Errorf("hit %d starts with %v, want %v as the first hit does", i/2+1, offers[i].GetChoice(), first)
		}
	}
}
