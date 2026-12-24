package leaktest

import (
	"strings"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The push a feature of the table offers on a hit (#869). Toren hits a skeleton, rolls the damage and answers the offer,
// and every read is asked after each step. The offer is the attacker's player's and the master's: another player reads no
// offer id, and an answer of theirs is refused as one for an offer that does not exist. The skeleton's save, its die and
// its total, are the master's; the line says to the attacker's player only how it ended. The table screen names no feature
// of the table (RN-23). The DC is not a secret from the attacker's player: the offer carries it.

const (
	featurePushName = "Puxão Zorvak4321"
	featureSaveFace = 4 // the skeleton's save: it fails

	kindFeaturePushOffer = "feature-push-offer"

	// The table races of Toren and of the master's enemy: two entries of a kind may not share a name.
	torenRaceName = "Raça de Teste da Mesa"
	enemyRaceName = "Raça do Inimigo de Teste"
	// inertTraitName is the trait of no effect: a table without the feature has the same race otherwise.
	inertTraitName = "Traço sem efeito"
)

// featurePushRace makes Toren of a table race whose trait pushes on a hit, with a Strength save.
func (rt *rollsTable) featurePushRace() {
	key := rt.featurePushEntry()
	rt.changeToren(func(f *charactersv1.FullSheet) { f.RaceKey = key })
}

// twoAttackPusher is featurePushRace for a Toren with two attacks an action, with the push once a turn or on each hit.
func (rt *rollsTable) twoAttackPusher(frequency string) {
	key := rt.featurePushEntryOf(featurePushName, frequency)
	rt.changeToren(func(f *charactersv1.FullSheet) {
		f.RaceKey, f.Classes = key, []*charactersv1.ClassLevel{{ClassKey: "class:paladin", Level: 5}}
	})
}

func (rt *rollsTable) changeToren(edit func(*charactersv1.FullSheet)) {
	sheet := rt.toren.GetSheet()
	edit(sheet.GetFull())
	rt.toren = must(rt.master.characters.UpdateCharacter(rt.t.Context(), rq(&charactersv1.UpdateCharacterRequest{
		CampaignId: rt.campaign, CharacterId: rt.toren.GetId(), Revision: rt.toren.GetRevision(), Name: rt.toren.GetName(), Sheet: sheet,
	}))).GetCharacter()
}

// featurePushEntry creates the table race whose trait pushes, and returns its key.
func (rt *rollsTable) featurePushEntry() string {
	return rt.featurePushEntryOf(featurePushName, "each_hit")
}

func (rt *rollsTable) featurePushEntryOf(name, frequency string) string {
	return rt.tableRaceOf(torenRaceName, name, pushEffects(frequency))
}

// inertRace makes Toren of the same table race with a trait that does nothing: a race:human Toren would differ from the
// one with the feature in his Strength (and so in his jumps), and in the writes his sheet and the content got.
func (rt *rollsTable) inertRace() {
	key := rt.tableRaceOf(torenRaceName, inertTraitName, nil)
	rt.changeToren(func(f *charactersv1.FullSheet) { f.RaceKey = key })
}

// pushEffects are the effects of the trait that pushes.
func pushEffects(frequency string) []*rulesv1.TableEffect {
	return []*rulesv1.TableEffect{{Type: "hit_rider", ForcedMove: "push", ForcedMoveFt: 10, Frequency: frequency, SaveAbility: "str", Ability: "str"}}
}

// tableRaceOf creates a table race with one trait, and returns its key.
func (rt *rollsTable) tableRaceOf(race, trait string, effects []*rulesv1.TableEffect) string {
	entry := must(rt.master.table.CreateTableEntry(rt.t.Context(), rq(&rulesv1.CreateTableEntryRequest{
		CampaignId: rt.campaign, Body: &rulesv1.CreateTableEntryRequest_TableRace{TableRace: &rulesv1.TableRace{
			NamePt: race, Size: "Medium", SpeedFt: 30, Languages: []string{"language:common"},
			Traits: []*rulesv1.TableFeature{{NamePt: trait, DescPt: []string{"Texto de teste."}, Effects: effects}},
		}},
	}))).GetEntry()
	return entry.GetKey()
}

// featureOffersOf are the features' offers p reads.
func (rt *rollsTable) featureOffersOf(p *person) []*playv1.HitRiderOffer {
	var out []*playv1.HitRiderOffer
	for _, o := range rt.encounterOf(p).GetHitRiders() {
		if o.GetKind() == playv1.HitRiderKind_HIT_RIDER_KIND_FEATURE {
			out = append(out, o)
		}
	}
	return out
}

// refusalOf is the message of p's answer to the offer, which has to be refused.
func (rt *rollsTable) refusalOf(t *testing.T, p *person, id string) string {
	t.Helper()
	_, err := p.combat.UseHitRider(t.Context(), rq(&playv1.UseHitRiderRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), RiderId: id, Choice: playv1.HitRiderChoice_HIT_RIDER_CHOICE_PUSH, IdempotencyKey: newKey(),
	}))
	if err == nil {
		t.Fatalf("%s answered an offer that is not theirs", p.name)
	}
	return err.Error()
}

func TestAFeaturesPushIsTheAttackersAndTheMastersAlone(t *testing.T) {
	rt := newRollsTableWith(t, func(rt *rollsTable) { rt.featurePushRace() })
	caio := rt.caio
	rt.buildRows()
	rt.toTurn(labelToren)
	rt.ask(t, "the combat begins")

	id := rt.openTorensPush(t)
	rt.ask(t, "the offer is open")
	rt.checkOfferIsNotAnas(t, id)

	rt.dice.ScriptFor(t, 20, featureSaveFace)
	rt.keepReply(t, caio, "the answer", must(caio.combat.UseHitRider(t.Context(), rq(&playv1.UseHitRiderRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), RiderId: id, Choice: playv1.HitRiderChoice_HIT_RIDER_CHOICE_PUSH, IdempotencyKey: newKey(),
	}))))
	rt.ask(t, "the offer is answered")

	rt.checkSaveLinesOfThePush(t)
	rt.checkScreenNamesNoFeature(t)
	rt.endTurn(caio)
	if theirs, bogus := rt.refusalOf(t, caio, id), rt.refusalOf(t, caio, newKey()); theirs != bogus {
		t.Errorf("a late answer and a bogus one differ: %q and %q", theirs, bogus)
	}
	rt.ask(t, "the turn is over")
}

// openTorensPush hits the skeleton and rolls the damage, checks that Caio and the master read the offer, and keeps its id
// as a secret of Caio's.
func (rt *rollsTable) openTorensPush(t *testing.T) string {
	t.Helper()
	caio := rt.caio
	hit := rt.mustAttack(caio, labelToren, dagger, "Esqueleto", []int32{19}, nil)
	rt.dice.ScriptFor(t, 4, 1)
	rt.keepReply(t, caio, "the damage", rt.damage(caio, hit.GetPendingDamage().GetId(), func(r *playv1.RollDamageRequest) {
		r.ExtrasChosen, r.Roll = true, &playv1.RollDamageRequest_RollInApp{RollInApp: true}
	}))
	offers := rt.featureOffersOf(caio)
	if len(offers) != 1 || offers[0].GetActionNamePt() != featurePushName {
		t.Fatalf("Caio reads the offers %v, want the push", offers)
	}
	if got := rt.featureOffersOf(rt.master); len(got) != 1 {
		t.Fatalf("the master reads %d offers, want one: the positive control", len(got))
	}
	id := offers[0].GetId()
	rt.secrets.id(kindFeaturePushOffer, id, caio)
	return id
}

// checkOfferIsNotAnas checks that Ana reads no offer, and is refused as for one that does not exist.
func (rt *rollsTable) checkOfferIsNotAnas(t *testing.T, id string) {
	t.Helper()
	if got := rt.featureOffersOf(rt.ana); len(got) != 0 {
		t.Errorf("Ana reads the offers %v", got)
	}
	if theirs, bogus := rt.refusalOf(t, rt.ana, id), rt.refusalOf(t, rt.ana, newKey()); theirs != bogus {
		t.Errorf("Ana's refusals differ: %q and %q", theirs, bogus)
	}
}

// checkSaveLinesOfThePush checks the line of the answer: the skeleton's numbers and the feature's name are the master's to
// read, the players read the line without the numbers.
func (rt *rollsTable) checkSaveLinesOfThePush(t *testing.T) {
	t.Helper()
	lines := rt.saveLines(rt.master)
	if len(lines) != 1 || !lines[0].GetHitRider().GetNumbers() || lines[0].GetHitRider().GetD20() != featureSaveFace {
		t.Fatalf("the master reads %v, want the line with the die: the positive control", lines)
	}
	players := []*person{rt.caio, rt.ana}
	for _, p := range players {
		rt.checkNoSaveNumbers(t, p)
	}
	// The positive controls of the two loops: the master reads the feature's name in the line, and the players read the line.
	if got := lines[0].GetHitRider().GetSourceNamePt(); got != featurePushName {
		t.Errorf("the master's line names %q, want the feature: the positive control", got)
	}
	for _, p := range players {
		if len(rt.saveLines(p)) == 0 {
			t.Errorf("%s reads no line of the answer: the positive control", p.name)
		}
	}
}

func (rt *rollsTable) checkNoSaveNumbers(t *testing.T, p *person) {
	t.Helper()
	for _, line := range rt.saveLines(p) {
		r := line.GetHitRider()
		if r.GetNumbers() || r.GetD20() != 0 || r.GetSaveTotal() != 0 || r.GetDc() != 0 {
			t.Errorf("%s reads the skeleton's numbers: %v", p.name, r)
		}
	}
}

// checkScreenNamesNoFeature checks that the table screen prints lines of the turn, and none names the table's feature.
func (rt *rollsTable) checkScreenNamesNoFeature(t *testing.T) {
	t.Helper()
	screen := must(rt.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: rt.campaign})))
	if len(screen.GetStage().GetCombat().GetLog()) == 0 {
		t.Error("the table screen prints no line of the turn: the positive control")
	}
	for _, line := range screen.GetStage().GetCombat().GetLog() {
		if containsFeature(line) {
			t.Errorf("the table screen names the table's feature: %q", line)
		}
	}
}

func containsFeature(line string) bool { return strings.Contains(line, "Zorvak4321") }
