package leaktest

import (
	"strings"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A spell's area in a combat without a map is a list of who is in it. A hidden creature in that list, put there or taken
// out by the master's edit or by the caster's own move, reaches no player: not the combat, the log, the table screen or
// the stream. The master holds it (the positive control).

// theatreTable is a combat without a map: Ana's druid with Moonbeam, a creature everyone sees and a hidden one.
type theatreTable struct {
	*world
	enc                  *playv1.Encounter
	druid, seen, lurker  *charactersv1.Character
	druidC, seenC, lurkC string
	casterC              string // the hidden druid, when the table has one
	lurkerName           string
}

func newTheatreTable(t *testing.T) *theatreTable {
	t.Helper()
	return newTheatreTableOf(t, false)
}

// newTheatreTableOf is newTheatreTable with, when asked, a hidden NPC druid with Moonbeam (casterC).
func newTheatreTableOf(t *testing.T, hiddenDruid bool) *theatreTable {
	t.Helper()
	w := &world{stack: newStack(t), secrets: newSecrets(), pts: map[string]*mapsv1.MapPoint{}, puzzles: map[string]*playv1.Puzzle{}, notes: map[string]string{}}
	z := &theatreTable{world: w}
	ctx := t.Context()
	w.buildPeople()
	m := w.master
	w.session = must(m.play.StartGameSession(ctx, rq(&playv1.StartGameSessionRequest{CampaignId: w.campaign}))).GetGameSession().GetId()
	spells := []string{"spell:moonbeam"}
	z.druid = must(w.ana.characters.CreateCharacter(ctx, rq(&charactersv1.CreateCharacterRequest{
		CampaignId: w.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, Name: "Salvia",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 10, Wisdom: 16, Charisma: 8},
			RaceKey:    "race:human", Classes: []*charactersv1.ClassLevel{{ClassKey: "class:druid", Level: 3}},
			PreparedSpellKeys: spells,
		}}},
	}))).GetCharacter()
	z.seen, _ = w.npc("theatre-seen", &charactersv1.BasicSheet{HitPointsMax: 60, ArmorClass: 12, SpeedFt: 30})
	w.allow("theatre-seen-name", w.ana, w.caio)
	z.lurker, z.lurkerName = w.npc("theatre-lurker", &charactersv1.BasicSheet{HitPointsMax: 60, ArmorClass: 12, SpeedFt: 30})
	participants := []*playv1.Participant{{CharacterId: z.seen.GetId(), Hidden: new(false)}, {CharacterId: z.lurker.GetId(), Hidden: new(true)}}
	var caster *charactersv1.Character
	if hiddenDruid {
		caster = must(m.characters.CreateCharacter(ctx, rq(&charactersv1.CreateCharacterRequest{
			CampaignId: w.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: w.secrets.marker("theatre-caster-name"),
			Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
				BaseScores: &rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 10, Wisdom: 16, Charisma: 8},
				RaceKey:    "race:human", Classes: []*charactersv1.ClassLevel{{ClassKey: "class:druid", Level: 3}},
				PreparedSpellKeys: spells,
			}}},
		}))).GetCharacter()
		participants = append(participants, &playv1.Participant{CharacterId: caster.GetId(), Hidden: new(true)})
	}
	e := must(m.combat.StartEncounter(ctx, rq(&playv1.StartEncounterRequest{
		CampaignId: w.campaign, IdempotencyKey: newKey(), Name: w.secrets.public("theatre-encounter"), Mode: playv1.EncounterMode_ENCOUNTER_MODE_THEATRE,
		Participants: participants,
	}))).GetEncounter()
	for _, c := range e.GetCombatants() {
		if caster != nil && c.GetCharacterId() == caster.GetId() {
			z.casterC = c.GetId()
		}
		switch c.GetCharacterId() {
		case z.druid.GetId():
			z.druidC = c.GetId()
		case z.seen.GetId():
			z.seenC = c.GetId()
		case z.lurker.GetId():
			z.lurkC = c.GetId()
		}
		if c.GetKind() == playv1.CombatantKind_COMBATANT_KIND_PLAYER {
			must(m.combat.SubmitInitiative(ctx, rq(&playv1.SubmitInitiativeRequest{
				CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: c.GetId(), IdempotencyKey: newKey(),
				Roll: &playv1.SubmitInitiativeRequest_D20Face{D20Face: 12},
			})))
		}
	}
	z.enc = must(m.combat.BeginCombat(ctx, rq(&playv1.BeginCombatRequest{CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey()}))).GetEncounter()
	return z
}

// endTurn ends the turn that is running, whoever's it is.
func (z *theatreTable) endTurn() {
	cur := z.current()
	must(z.master.combat.EndTurn(z.t.Context(), rq(&playv1.EndTurnRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId(), IdempotencyKey: newKey(), ExpectedCombatantId: cur.GetCurrentCombatantId(), ExpectedRound: cur.GetRound()})))
}

func (z *theatreTable) current() *playv1.Encounter {
	return must(z.master.combat.GetEncounter(z.t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: z.campaign}))).GetEncounter()
}

// untilDruid passes the turns until it is the druid's.
func (z *theatreTable) untilDruid() {
	for range 20 {
		if z.current().GetCurrentCombatantId() == z.druidC {
			return
		}
		z.endTurn()
	}
	z.t.Fatal("the turn never came to the druid")
}

// cast lays the Moonbeam on the listed combatants, as the druid's player.
func (z *theatreTable) cast(ids ...string) string {
	req := &playv1.CastSpellRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), CasterId: z.druidC, SpellKey: "spell:moonbeam", Slot: &playv1.SpellSlot{Level: 2}, IdempotencyKey: newKey(),
	}
	for _, id := range ids {
		req.Targets = append(req.Targets, &playv1.SpellTarget{CombatantId: id})
	}
	zones := must(z.ana.combat.CastSpell(z.t.Context(), rq(req))).GetEncounter().GetZones()
	if len(zones) != 1 {
		z.t.Fatalf("the cast leaves the zones %v, want the beam", zones)
	}
	return zones[0].GetId()
}

// edit sends the master's edit of the list: seen is the list before it, to the new one.
func (z *theatreTable) edit(zoneID string, seen, to []string) {
	list := func(ids []string) (out []*playv1.SpellZoneMember) {
		for _, id := range ids {
			out = append(out, &playv1.SpellZoneMember{CombatantId: id})
		}
		return out
	}
	must(z.master.combat.SetSpellZoneMembers(z.t.Context(), rq(&playv1.SetSpellZoneMembersRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), ZoneId: zoneID, Seen: list(seen), Members: list(to), IdempotencyKey: newKey(),
	})))
}

// read is everything of the combat a person receives: the combat and its log.
func (z *theatreTable) read(p *person) string {
	ctx := z.t.Context()
	var b strings.Builder
	b.WriteString(jsonOf(must(p.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: z.campaign})))))
	b.WriteString(jsonOf(must(p.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()})))))
	return b.String()
}

func (z *theatreTable) streams() map[*person]*streamWatcher {
	out := map[*person]*streamWatcher{}
	for _, p := range []*person{z.master, z.ana, z.caio} {
		out[p] = z.watchStream(p)
	}
	return out
}

// noPlayerHoldsTheLurker checks the master's combat holds the hidden creature and no player's, the table screen's or
// stream's does. The streams end with the session.
func (z *theatreTable) noPlayerHoldsTheLurker(watchers map[*person]*streamWatcher) {
	ctx := z.t.Context()
	needles := []string{z.lurkerName, z.lurker.GetId(), z.lurkC}
	requireHolds(z.t, z.master.name, "the master's combat", z.read(z.master), needles)
	for _, p := range []*person{z.ana, z.caio} {
		requireClean(z.t, p.name, "the combat and its log", z.read(p), needles)
	}
	screen := must(z.master.screen.GetTableScreen(ctx, rq(&playv1.GetTableScreenRequest{CampaignId: z.campaign})))
	requireClean(z.t, "the table screen", "its read", jsonOf(screen), needles)
	zt := &zoneTable{world: z.world, enc: z.enc}
	events := zt.endAndCollect(watchers)
	for _, p := range []*person{z.ana, z.caio} {
		requireClean(z.t, p.name, "the stream", bytesOf(events[p]), needles)
	}
}

func TestAHiddenMemberOfAnAreaWithoutAMapReachesNoPlayer(t *testing.T) {
	for name, act := range map[string]func(z *theatreTable){
		"the master's edit puts it in": func(z *theatreTable) {
			id := z.cast(z.seenC)
			z.edit(id, []string{z.seenC}, []string{z.seenC, z.lurkC})
		},
		"the master's edit takes it out": func(z *theatreTable) {
			id := z.cast(z.seenC)
			z.edit(id, []string{z.seenC}, []string{z.seenC, z.lurkC})
			z.edit(id, []string{z.seenC, z.lurkC}, []string{z.seenC})
			z.edit(id, []string{z.seenC}, []string{z.seenC, z.lurkC})
		},
		"the caster's move drops it": func(z *theatreTable) {
			id := z.cast(z.seenC)
			z.edit(id, []string{z.seenC}, []string{z.seenC, z.lurkC})
			z.endTurn()
			z.untilDruid() // the next turn, with the action free
			must(z.ana.combat.MoveSpellZone(z.t.Context(), rq(&playv1.MoveSpellZoneRequest{
				CampaignId: z.campaign, EncounterId: z.enc.GetId(), ZoneId: id, CombatantIds: []string{z.seenC}, IdempotencyKey: newKey(),
			})))
		},
	} {
		t.Run(name, func(t *testing.T) {
			z := newTheatreTable(t)
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("%v", r)
				}
			}()
			z.untilDruid()
			watchers := z.streams()
			act(z)
			z.noPlayerHoldsTheLurker(watchers)
		})
	}
}
