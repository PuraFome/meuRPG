package leaktest

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A creature that acts with its owner's bonus action (#874), as a combatant: its owner and the master read its hit points,
// movement, distance and how long it stays; another player and the table screen read that it is there, and none of those.

const (
	commandedHP    = 5353
	commandedRange = 285
	commandedStays = "Fica por até 1 hora."
	commandedText  = "O canhão pisca Zorvak4321."
)

// commandedWorld is a world in which Ana's character, a guardian, has summoned the creature and the combat is running with it.
func commandedWorld(t *testing.T) (w *world, creatureID string) {
	t.Helper()
	w = &world{stack: newStack(t), secrets: newSecrets(), pts: map[string]*mapsv1.MapPoint{}, puzzles: map[string]*playv1.Puzzle{}, notes: map[string]string{}}
	w.buildPeople()
	ctx := t.Context()
	m := w.master
	w.session = must(m.play.StartGameSession(ctx, rq(&playv1.StartGameSessionRequest{CampaignId: w.campaign}))).GetGameSession().GetId()
	entry := must(m.table.CreateTableEntry(ctx, rq(&rulesv1.CreateTableEntryRequest{
		CampaignId: w.campaign, Body: &rulesv1.CreateTableEntryRequest_TableCreature{TableCreature: &rulesv1.TableCreature{
			NamePt: "Canhão", BaseKey: "monster:animated-armor", HitPoints: commandedHP,
			TextActions: []*rulesv1.TableCreatureTextAction{{NamePt: "Clarão", TextPt: commandedText}},
		}},
	}))).GetEntry()
	class := must(m.table.CreateTableEntry(ctx, rq(&rulesv1.CreateTableEntryRequest{
		CampaignId: w.campaign, Body: &rulesv1.CreateTableEntryRequest_TableClass{TableClass: summonerClass(
			"Artífice de Guarda", "Canhão de Guarda", "O artífice ergue um canhão.",
			&rulesv1.TableSummon{
				CreatureKeys: []string{entry.GetKey()}, Count: "1", MaxLive: 4, ResourceKey: "chamados",
				TurnMode: rulesv1.TableSummonTurnMode_TABLE_SUMMON_TURN_MODE_OWNER_BONUS_ACTION, CommandRangeFt: commandedRange,
				Duration: &rulesv1.TableSpellDuration{Kind: rulesv1.SpellDurationKind_SPELL_DURATION_KIND_TIMED, Amount: 1, Unit: rulesv1.SpellDurationUnit_SPELL_DURATION_UNIT_HOUR},
			},
		)},
	}))).GetEntry()
	w.notes["commandedEntry"] = entry.GetKey()
	w.pens = must(w.ana.characters.CreateCharacter(ctx, rq(&charactersv1.CreateCharacterRequest{
		CampaignId: w.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, Name: "Pensantus",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8},
			RaceKey:    "race:gnome", Classes: []*charactersv1.ClassLevel{{ClassKey: class.GetKey(), Level: 1}},
		}}},
	}))).GetCharacter()
	w.toren = must(w.caio.characters.CreateCharacter(ctx, rq(&charactersv1.CreateCharacterRequest{
		CampaignId: w.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, Name: "Toren",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 10, Wisdom: 16, Charisma: 8},
			RaceKey:    "race:human", Classes: []*charactersv1.ClassLevel{{ClassKey: "class:druid", Level: 3}},
			PreparedSpellKeys: []string{"spell:flaming-sphere"},
		}}},
	}))).GetCharacter()
	opts := must(w.ana.characters.GetSummonOptions(ctx, rq(&charactersv1.GetSummonOptionsRequest{CampaignId: w.campaign, CharacterId: w.pens.GetId()}))).GetSpells()
	must(w.ana.play.CastSummon(ctx, rq(&playv1.CastSummonRequest{
		CampaignId: w.campaign, CharacterId: w.pens.GetId(), SpellKey: opts[0].GetSpellKey(), GrantedBy: opts[0].GetGrantedBy(), IdempotencyKey: newKey(),
		Summon: &playv1.SummonChoice{CreatureKeys: []string{entry.GetKey()}},
	})))
	foe, _ := w.npc("commanded-foe", &charactersv1.BasicSheet{HitPointsMax: 40, ArmorClass: 12, SpeedFt: 30})
	e := must(m.combat.StartEncounter(ctx, rq(&playv1.StartEncounterRequest{
		CampaignId: w.campaign, IdempotencyKey: newKey(), Name: "Ponte", Mode: playv1.EncounterMode_ENCOUNTER_MODE_THEATRE,
		Participants: []*playv1.Participant{{CharacterId: foe.GetId()}},
	}))).GetEncounter()
	for label, face := range map[string]int32{"Pensantus": 18, "Toren": 5} {
		w.rollInitiativeOf(e, label, face)
	}
	w.encounter = must(m.combat.BeginCombat(ctx, rq(&playv1.BeginCombatRequest{CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey()}))).GetEncounter()
	creatureID = w.creatureIn(w.master, "master").GetId()
	w.secrets.add(&canary{needle: "5353", kind: "commanded-creature-hp", numeric: true, value: commandedHP, fields: []string{"hit_points_current", "hit_points_max"}, readers: names([]*person{w.ana})})
	w.secrets.add(&canary{needle: "285", kind: "commanded-creature-range", numeric: true, value: commandedRange, fields: []string{"command_range_ft"}, readers: names([]*person{w.ana})})
	w.secrets.add(&canary{needle: commandedStays, kind: "commanded-creature-stays", readers: names([]*person{w.ana})})
	return w, creatureID
}

func (w *world) rollInitiativeOf(e *playv1.Encounter, label string, face int32) {
	w.t.Helper()
	for _, c := range e.GetCombatants() {
		if c.GetLabel() == label {
			must(w.master.combat.SubmitInitiative(w.t.Context(), rq(&playv1.SubmitInitiativeRequest{
				CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: c.GetId(), IdempotencyKey: newKey(),
				Roll: &playv1.SubmitInitiativeRequest_D20Face{D20Face: face},
			})))
			return
		}
	}
	w.t.Fatalf("no combatant %q", label)
}

// creatureIn is the creature of the combat as p reads it.
func (w *world) creatureIn(p *person, who string) *playv1.Combatant {
	w.t.Helper()
	for _, c := range must(p.combat.GetEncounter(w.t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter().GetCombatants() {
		if c.GetKind() == playv1.CombatantKind_COMBATANT_KIND_CREATURE {
			return c
		}
	}
	w.t.Fatalf("%s reads no creature in the combat", who)
	return nil
}

// commandedFields are the fields that differ between readers.
type commandedFields struct {
	ActsOnBonus, HasHP   bool
	RangeFt, Speed, Left int32
	Stays, Owner         string
	HasInitiative        bool
}

func commandedFieldsOf(c *playv1.Combatant) commandedFields {
	return commandedFields{
		ActsOnBonus: c.GetActsOnOwnerBonus(), HasHP: c.HitPointsCurrent != nil, RangeFt: c.GetCommandRangeFt(), Speed: c.GetSpeedFt(),
		Left: c.GetMovementLeftFt(), Stays: c.GetStaysPt(), Owner: c.GetOwnerCharacterId(), HasInitiative: c.Initiative != nil,
	}
}

func TestACreatureCommandedByItsOwnerShowsNothingToTheOthers(t *testing.T) {
	w, _ := commandedWorld(t)
	full := commandedFields{ActsOnBonus: true, HasHP: true, RangeFt: commandedRange, Speed: 25, Left: 25, Stays: commandedStays, Owner: w.pens.GetId()}
	other := commandedFields{ActsOnBonus: true, Owner: w.pens.GetId()}
	for who, tc := range map[string]struct {
		p    *person
		want commandedFields
	}{"master": {w.master, full}, "owner": {w.ana, full}, "other player": {w.caio, other}} {
		if got := commandedFieldsOf(w.creatureIn(tc.p, who)); got != tc.want {
			t.Errorf("%s reads %+v, want %+v", who, got, tc.want)
		}
	}
	screen := w.master.call(playv1connect.TableScreenServiceGetTableScreenProcedure, &playv1.GetTableScreenRequest{CampaignId: w.campaign})
	if !screen.ok() {
		t.Fatalf("the table screen: %d %s", screen.status, screen.body)
	}
	for _, f := range w.inspect(w.tvReader(), screen, nil) {
		t.Errorf("the table screen: %s", f)
	}
	for _, r := range w.reads(w.caio) {
		for _, f := range w.inspect(w.caio, r, nil) {
			t.Errorf("%s: %s", w.caio.name, f)
		}
	}
}

// "Usar" writes a line with the action's name; its text is the owner's and the master's.
func TestTheTextOfACommandedCreaturesActionIsItsOwnersAlone(t *testing.T) {
	w, creatureID := commandedWorld(t)
	w.secrets.add(&canary{needle: "Zorvak4321", kind: "commanded-creature-text", readers: names([]*person{w.ana})})
	var key string
	options := must(w.ana.combat.GetTurnOptions(t.Context(), rq(&playv1.GetTurnOptionsRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: creatureID,
	}))).GetOptions()
	for _, a := range options.GetStandardActions() {
		if a.GetAction().GetNamePt() == "Clarão" {
			key = a.GetAction().GetKey()
		}
	}
	must(w.ana.combat.UseCreatureAction(t.Context(), rq(&playv1.UseCreatureActionRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: creatureID, ActionKey: key, IdempotencyKey: newKey(),
	})))
	w.wantNothingLeaked()
}

// Why no order can be given is read by the owner and the master alone.
func TestWhyACreatureTakesNoOrderIsItsOwnersAlone(t *testing.T) {
	w, creatureID := commandedWorld(t)
	before := w.creatureIn(w.caio, "other player")
	must(w.master.combat.SetCombatantConditions(t.Context(), rq(&playv1.SetCombatantConditionsRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: w.combatantNamed("Pensantus"), IdempotencyKey: newKey(),
		Conditions: &playv1.ConditionList{Keys: []string{"condition:incapacitated"}},
	})))
	want := rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_COMMAND_OWNER_CANNOT_ACT
	for who, p := range map[string]*person{"master": w.master, "owner": w.ana} {
		if got := w.creatureIn(p, who).GetCommandBlock(); got != want {
			t.Errorf("%s reads command_block %v, want %v", who, got, want)
		}
	}
	after := w.creatureIn(w.caio, "other player")
	if after.GetCommandBlock() != 0 || after.GetCommanded() || !proto.Equal(before, after) {
		t.Errorf("another player's creature %s changed with the reason:\n%v\n%v", creatureID, before, after)
	}
	w.wantNothingLeaked()
}

// commandedCombat is the combat as p reads it now.
func (w *world) commandedCombat(p *person) *playv1.Encounter {
	w.t.Helper()
	return must(p.combat.GetEncounter(w.t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter()
}

// endCommandedTurn has the master end the turn on course.
func (w *world) endCommandedTurn() {
	w.t.Helper()
	e := w.commandedCombat(w.master)
	must(w.master.combat.EndTurn(w.t.Context(), rq(&playv1.EndTurnRequest{CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey(), ExpectedCombatantId: e.GetCurrentCombatantId(), ExpectedRound: e.GetRound()})))
}

// passCommandedTo ends turns until the combatant of the label is on turn.
func (w *world) passCommandedTo(label string) {
	w.t.Helper()
	who := w.combatantNamed(label)
	for range 12 {
		if w.commandedCombat(w.master).GetCurrentCombatantId() == who {
			return
		}
		w.endCommandedTurn()
	}
	w.t.Fatalf("%s never came on turn", label)
}

// sphereOverHidden hides the creature, has Toren cast a sphere and the master list the creature near it, and ends the turn
// of its owner, whose end the sphere asks it at.
func (w *world) sphereOverHidden(creatureID string) {
	w.t.Helper()
	ctx, id := w.t.Context(), w.encounter.GetId()
	must(w.master.combat.SetCombatantHidden(ctx, rq(&playv1.SetCombatantHiddenRequest{CampaignId: w.campaign, EncounterId: id, CombatantId: creatureID, IdempotencyKey: newKey(), Hidden: true})))
	w.passCommandedTo("Toren")
	pensantus := w.combatantNamed("Pensantus")
	zones := must(w.caio.combat.CastSpell(ctx, rq(&playv1.CastSpellRequest{
		CampaignId: w.campaign, EncounterId: id, CasterId: w.combatantNamed("Toren"), SpellKey: "spell:flaming-sphere", Slot: &playv1.SpellSlot{Level: 2},
		Targets: []*playv1.SpellTarget{{CombatantId: pensantus}}, IdempotencyKey: newKey(),
	}))).GetEncounter().GetZones()
	if len(zones) != 1 {
		w.t.Fatalf("the cast leaves the zones %v, want the sphere", zones)
	}
	near := func(i string) []*playv1.SpellZoneMember {
		return []*playv1.SpellZoneMember{{CombatantId: i, Near: true}}
	}
	must(w.master.combat.SetSpellZoneMembers(ctx, rq(&playv1.SetSpellZoneMembersRequest{
		CampaignId: w.campaign, EncounterId: id, ZoneId: zones[0].GetId(), Seen: near(pensantus), Members: near(creatureID), IdempotencyKey: newKey(),
	})))
	w.passCommandedTo("Pensantus")
	w.endCommandedTurn()
}

// logNamesTheCatch says whether p's log has a line of the sphere catching the creature.
func (w *world) logNamesTheCatch(p *person) bool {
	w.t.Helper()
	log := must(p.combat.ListCombatLog(w.t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId()})))
	for _, r := range log.GetRounds() {
		for _, en := range r.GetEntries() {
			if en.GetEffect().GetSourceKey() == "spell:flaming-sphere" && slices.Contains(en.GetEffect().GetTargetLabels(), "Canhão") {
				return true
			}
		}
	}
	return false
}

// A creature the other player does not see, listed near a sphere, is asked as its owner's part ends: the combat, its log
// and the table screen of the others hold nothing of it. The master holds it (the positive control).
func TestAHiddenCommandedCreatureNearASphereShowsNothingToTheOthers(t *testing.T) {
	w, creatureID := commandedWorld(t)
	w.sphereOverHidden(creatureID)

	if !w.logNamesTheCatch(w.master) {
		t.Error("the master's log has no line of the sphere catching the creature")
	}
	if w.logNamesTheCatch(w.caio) {
		t.Error("another player's log names the creature the sphere caught")
	}
	theirs := w.commandedCombat(w.caio)
	for _, z := range theirs.GetZones() {
		if slices.Contains(z.GetNearIds(), creatureID) || slices.Contains(z.GetCaughtIds(), creatureID) {
			t.Errorf("another player's zone lists the creature: %v", z)
		}
	}
	requireClean(t, w.caio.name, "the combat", jsonOf(theirs), []string{creatureID})
	screen := must(w.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign})))
	requireClean(t, "the table screen", "its read", jsonOf(screen), []string{creatureID})
	w.wantNothingLeaked()
}

// wantNothingLeaked inspects what another player and the table screen read.
func (w *world) wantNothingLeaked() {
	w.t.Helper()
	screen := w.master.call(playv1connect.TableScreenServiceGetTableScreenProcedure, &playv1.GetTableScreenRequest{CampaignId: w.campaign})
	if !screen.ok() {
		w.t.Fatalf("the table screen: %d %s", screen.status, screen.body)
	}
	for _, f := range w.inspect(w.tvReader(), screen, nil) {
		w.t.Errorf("the table screen: %s", f)
	}
	for _, r := range w.reads(w.caio) {
		for _, f := range w.inspect(w.caio, r, nil) {
			w.t.Errorf("%s: %s", w.caio.name, f)
		}
	}
}

// combatantNamed is the id of the combatant of the label, as the master reads it.
func (w *world) combatantNamed(label string) string {
	w.t.Helper()
	for _, c := range must(w.master.combat.GetEncounter(w.t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter().GetCombatants() {
		if c.GetLabel() == label {
			return c.GetId()
		}
	}
	w.t.Fatalf("no combatant %q", label)
	return ""
}
