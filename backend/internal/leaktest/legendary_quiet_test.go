package leaktest

import (
	"strings"
	"testing"

	campaignsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaigns/v1"
	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The quiet save (RN-10): a creature with Legendary Resistance that the caster's player does not see and that fails the
// save of an area spell. Two tables differ only in that trait: every read and hint of the players and of the table screen
// is the same up to the master's answer, and the caster's turn ends in both.

// quietSaveRead is what one table gave: each player's and the screen's reads and hints, and the master's window.
type quietSaveRead struct {
	read   map[string]string
	window *playv1.ReactionWindow
}

// quietSaveRun casts Fireball at a seen creature and a hidden dragon of the stat block, which all fail the save.
func quietSaveRun(t *testing.T, creature string) quietSaveRead {
	t.Helper()
	w := &world{stack: newStack(t), secrets: newSecrets(), pts: map[string]*mapsv1.MapPoint{}, puzzles: map[string]*playv1.Puzzle{}, notes: map[string]string{}}
	ctx := t.Context()
	w.buildPeople()
	m := w.master
	w.imgMap = w.image("quiet-map-image", 240, 160)
	newMap := func(kind string) string {
		return must(m.maps.CreateMap(ctx, rq(&mapsv1.CreateMapRequest{CampaignId: w.campaign, Name: w.secrets.public(kind), ImageId: w.imgMap}))).GetMap().GetId()
	}
	w.fogMap, w.map2 = newMap("quiet-map-name"), newMap("quiet-other-map-name")
	must(m.maps.SetMapRevealed(ctx, rq(&mapsv1.SetMapRevealedRequest{CampaignId: w.campaign, MapId: w.fogMap, Revealed: true})))
	must(m.maps.SetMapGrid(ctx, rq(&mapsv1.SetMapGridRequest{CampaignId: w.campaign, MapId: w.fogMap, Columns: 24})))
	w.session = must(m.play.StartGameSession(ctx, rq(&playv1.StartGameSessionRequest{CampaignId: w.campaign}))).GetGameSession().GetId()
	must(m.play.SetCurrentMap(ctx, rq(&playv1.SetCurrentMapRequest{CampaignId: w.campaign, MapId: w.fogMap})))
	spells := []string{"spell:fireball"}
	wizard := must(w.ana.characters.CreateCharacter(ctx, rq(&charactersv1.CreateCharacterRequest{
		CampaignId: w.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, Name: "Pensantus",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8},
			RaceKey:    "race:gnome", Classes: []*charactersv1.ClassLevel{{ClassKey: "class:wizard", Level: 5}},
			KnownSpellKeys: spells, PreparedSpellKeys: spells,
		}}},
	}))).GetCharacter()
	toren := w.pc(w.caio, "Toren", "race:human")
	seen, _ := w.npc("quiet-seen", &charactersv1.BasicSheet{HitPointsMax: 80, ArmorClass: 12, SpeedFt: 30})
	rules := must(m.campaigns.GetTableRules(ctx, rq(&campaignsv1.GetTableRulesRequest{CampaignId: w.campaign}))).GetRules()
	rules.HiddenAreaHits = campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_KEEP_HIDDEN
	must(m.campaigns.SetTableRules(ctx, rq(&campaignsv1.SetTableRulesRequest{CampaignId: w.campaign, Rules: rules})))

	shown := false
	e := must(m.combat.StartEncounter(ctx, rq(&playv1.StartEncounterRequest{
		CampaignId: w.campaign, IdempotencyKey: newKey(), Name: w.secrets.public("quiet-encounter"),
		Participants: []*playv1.Participant{{CharacterId: seen.GetId(), Hidden: &shown}},
	}))).GetEncounter()
	hide := true
	must(m.combat.AddMonsters(ctx, rq(&playv1.AddMonstersRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), CreatureKey: creature, Count: 1, Name: "Vulto", Hidden: &hide, IdempotencyKey: newKey(),
	})))
	read := func() *playv1.Encounter {
		return must(m.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter()
	}
	var caster, dragon string
	for _, c := range read().GetCombatants() {
		col, row := int32(10), int32(5)
		switch {
		case c.GetCharacterId() == wizard.GetId():
			caster, col = c.GetId(), 3
		case c.GetCharacterId() == toren.GetId():
			col, row = 2, 9
		case c.GetCharacterId() != seen.GetId():
			dragon, col, row = c.GetId(), 11, 5
		}
		if c.GetKind() == playv1.CombatantKind_COMBATANT_KIND_PLAYER {
			must(m.combat.SubmitInitiative(ctx, rq(&playv1.SubmitInitiativeRequest{
				CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: c.GetId(), IdempotencyKey: newKey(),
				Roll: &playv1.SubmitInitiativeRequest_D20Face{D20Face: 12},
			})))
		}
		must(m.combat.MoveCombatant(ctx, rq(&playv1.MoveCombatantRequest{CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: c.GetId(), IdempotencyKey: newKey(), Col: col, Row: row})))
	}
	must(m.combat.BeginCombat(ctx, rq(&playv1.BeginCombatRequest{CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey()})))
	for range 20 { // until the wizard's turn
		cur := read()
		if cur.GetCurrentCombatantId() == caster {
			break
		}
		must(m.combat.EndTurn(ctx, rq(&playv1.EndTurnRequest{CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey(), ExpectedCombatantId: cur.GetCurrentCombatantId(), ExpectedRound: cur.GetRound()})))
	}
	w.scriptD20(1)

	text := map[string]*strings.Builder{"Ana": {}, "Caio": {}, "screen": {}}
	readAll := func() {
		for _, p := range []*person{w.ana, w.caio} {
			_, _ = text[p.name].WriteString(jsonOf(must(p.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: w.campaign})))))
			_, _ = text[p.name].WriteString(jsonOf(must(p.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: e.GetId()})))))
		}
		_, _ = text["Ana"].WriteString(jsonOf(must(w.ana.combat.GetTurnOptions(ctx, rq(&playv1.GetTurnOptionsRequest{CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: caster})))))
		_, _ = text["screen"].WriteString(jsonOf(must(m.screen.GetTableScreen(ctx, rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign})))))
	}
	out := quietSaveRead{read: map[string]string{}}
	got := w.hiddenOnlyEvents(func() {
		req := &playv1.CastSpellRequest{
			CampaignId: w.campaign, EncounterId: e.GetId(), CasterId: caster, SpellKey: "spell:fireball", Slot: &playv1.SpellSlot{Level: 3}, IdempotencyKey: newKey(),
			Area: &playv1.CastSpellRequest_Origin{Origin: &playv1.SpellOrigin{Col: 10, Row: 5}},
		}
		for range 2 { // the answer, and the retried one
			_, _ = text["Ana"].WriteString(jsonOf(must(w.ana.combat.CastSpell(ctx, rq(req)))))
		}
		for _, rw := range read().GetReactionWindows() {
			if rw.GetKind() == playv1.ReactionKind_REACTION_KIND_LEGENDARY_RESISTANCE {
				out.window = rw
			}
		}
		readAll()
		pendings := func() []*playv1.PendingDamage {
			return must(m.combat.GetTurnOptions(ctx, rq(&playv1.GetTurnOptionsRequest{CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: caster}))).GetPendingDamages()
		}
		for _, p := range must(w.ana.combat.GetTurnOptions(ctx, rq(&playv1.GetTurnOptionsRequest{CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: caster}))).GetPendingDamages() {
			if p.GetStatus() == playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_AWAITING_ROLL {
				_, _ = w.ana.combat.RollDamage(ctx, rq(&playv1.RollDamageRequest{ // one roll covers the area: a later one is refused
					CampaignId: w.campaign, EncounterId: e.GetId(), PendingDamageId: p.GetId(), IdempotencyKey: newKey(), Roll: &playv1.RollDamageRequest_RollInApp{RollInApp: true},
				}))
			}
		}
		for _, p := range pendings() {
			_, _ = m.combat.ApplyPendingDamage(ctx, rq(&playv1.ApplyPendingDamageRequest{CampaignId: w.campaign, EncounterId: e.GetId(), PendingDamageId: p.GetId(), IdempotencyKey: newKey()})) // one applied already is refused
		}
		must(w.ana.combat.EndTurn(ctx, rq(&playv1.EndTurnRequest{CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey(), ExpectedCombatantId: caster})))
		readAll()
	})
	if dragon == "" {
		t.Fatal("no dragon in the combat")
	}
	for name, b := range text {
		if name != "screen" {
			b.WriteString(strings.Join(got[name], "\n"))
		}
		out.read[name] = normalizeRead(b.String())
	}
	return out
}

func TestAQuietLegendaryResistanceReadsAsNoneToThePlayers(t *testing.T) {
	var with, without quietSaveRead
	t.Run("with the trait", func(t *testing.T) { with = quietSaveRun(t, dragonKey) })
	t.Run("without it", func(t *testing.T) { without = quietSaveRun(t, "monster:young-red-dragon") })
	for name := range with.read {
		if with.read[name] != without.read[name] {
			t.Errorf("%s reads the two tables differently:\n--- with the trait\n%s\n--- without\n%s", name, with.read[name], without.read[name])
		}
	}
	offers := with.window.GetLegendaryResistance().GetOffers()
	if len(offers) != 1 || offers[0].GetD20() != 1 || offers[0].GetDc() == 0 || offers[0].GetUsesLeft() != 3 {
		t.Errorf("the master's window offers %v, want the dragon's 1 with its DC and 3 uses", offers)
	}
	if without.window != nil {
		t.Errorf("the table without the trait has a window: %v", without.window)
	}
}
