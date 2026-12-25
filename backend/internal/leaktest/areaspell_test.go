package leaktest

import (
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	campaignsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaigns/v1"
	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// An area spell a player casts that hits a hidden creature (RN-10, RN-20). The effect
// is the creature's like anybody's, and until the master reveals it nothing a player
// receives names or counts it: not the preview, the cast's answer, the combat, the
// log, the turn options, nor the stream. After a reveal the creature is on the map,
// but the line of the cast still does not say it was hit. The master's own copies are
// the positive control: the scan finds the needles there.

// areaLeak is the marker a hidden creature's name carries, and what else names it.
type areaLeak struct {
	name, characterID, combatantID, question string
}

func (l areaLeak) needles() []string {
	out := []string{l.name, l.characterID, l.combatantID}
	if l.question != "" {
		out = append(out, l.question)
	}
	return out
}

func jsonOf(m proto.Message) string {
	b, err := protojson.Marshal(m)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// namesAny returns the needles found in the text.
func namesAny(text string, needles []string) []string {
	var out []string
	for _, n := range needles {
		if n != "" && strings.Contains(text, n) {
			out = append(out, n)
		}
	}
	return out
}

// areaRow is a spell of an area placed at a point, and whether its cast leaves damage to roll.
type areaRow struct {
	spell  string
	level  int32
	damage bool
}

func TestAnAreaSpellThatHitsAHiddenCreatureNamesItToNoPlayerBeforeTheReveal(t *testing.T) {
	for _, row := range []areaRow{
		{"spell:fireball", 3, true},          // a sphere
		{"spell:hypnotic-pattern", 3, false}, // a cube at a distance
	} {
		t.Run(row.spell, func(t *testing.T) { checkAnAreaOnAHiddenCreature(t, row) })
	}
}

// areaScene is the table of one row: the caster, the fight, what names the hidden creature and who reads it.
type areaScene struct {
	w                               *world
	row                             areaRow
	e                               *playv1.Encounter
	cast                            *playv1.CastSpellResponse
	leak                            areaLeak
	casterCombatant, torenCombatant string
	seenName                        string
	wizard, toren, seen, hidden     *charactersv1.Character
	watchers                        map[*person]*streamWatcher
}

func checkAnAreaOnAHiddenCreature(t *testing.T, row areaRow) {
	t.Helper()
	defer func() { // a failed call anywhere in the row panics (must): fail the row, not the package
		if r := recover(); r != nil {
			t.Fatalf("the row of %s: %v", row.spell, r)
		}
	}()
	s := newAreaScene(t, row)
	s.beginFight(t)
	s.checkTheCast(t)
	if row.damage {
		s.rollTheDamage(t)
	}
	s.checkTheAnswerAndTheReveal(t)
	s.checkTheStream(t)
}

// players are the two players of the table.
func (s *areaScene) players() []*person { return []*person{s.w.ana, s.w.caio} }

// readAll is what a player reads of the combat, as text.
func (s *areaScene) readAll(t *testing.T, p *person) string {
	t.Helper()
	ctx, w := t.Context(), s.w
	var b strings.Builder
	b.WriteString(jsonOf(must(p.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: w.campaign})))))
	b.WriteString(jsonOf(must(p.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: s.e.GetId()})))))
	if p == w.ana {
		b.WriteString(jsonOf(must(p.combat.GetTurnOptions(ctx, rq(&playv1.GetTurnOptionsRequest{CampaignId: w.campaign, EncounterId: s.e.GetId(), CombatantId: s.casterCombatant})))))
	}
	return b.String()
}

// newAreaScene is the world of the row: a fog map, the wizard with the row's spell, Toren and two NPCs, one to be hidden.
func newAreaScene(t *testing.T, row areaRow) *areaScene {
	t.Helper()
	w := &world{stack: newStack(t), secrets: newSecrets(), pts: map[string]*mapsv1.MapPoint{}, puzzles: map[string]*playv1.Puzzle{}, notes: map[string]string{}}
	ctx := t.Context()
	w.buildPeople()
	m := w.master
	w.imgMap = w.image("area-map-image", 240, 160)
	w.fogMap = must(m.maps.CreateMap(ctx, rq(&mapsv1.CreateMapRequest{CampaignId: w.campaign, Name: w.secrets.public("area-map-name"), ImageId: w.imgMap}))).GetMap().GetId()
	must(m.maps.SetMapRevealed(ctx, rq(&mapsv1.SetMapRevealedRequest{CampaignId: w.campaign, MapId: w.fogMap, Revealed: true})))
	must(m.maps.SetMapGrid(ctx, rq(&mapsv1.SetMapGridRequest{CampaignId: w.campaign, MapId: w.fogMap, Columns: 24})))
	w.session = must(m.play.StartGameSession(ctx, rq(&playv1.StartGameSessionRequest{CampaignId: w.campaign}))).GetGameSession().GetId()
	must(m.play.SetCurrentMap(ctx, rq(&playv1.SetCurrentMapRequest{CampaignId: w.campaign, MapId: w.fogMap})))

	spells := []string{row.spell}
	wizard := must(w.ana.characters.CreateCharacter(ctx, rq(&charactersv1.CreateCharacterRequest{
		CampaignId: w.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, Name: "Pensantus",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8},
			RaceKey:    "race:gnome", Classes: []*charactersv1.ClassLevel{{ClassKey: "class:wizard", Level: 5}},
			KnownSpellKeys: spells, PreparedSpellKeys: spells,
		}}},
	}))).GetCharacter()
	toren := w.pc(w.caio, "Toren", "race:human")
	seen, seenName := w.npc("area-seen", &charactersv1.BasicSheet{HitPointsMax: 40, ArmorClass: 12, SpeedFt: 30})
	hidden, hiddenName := w.npc("area-hidden", &charactersv1.BasicSheet{HitPointsMax: 40, ArmorClass: 12, SpeedFt: 30})
	w.allow("area-seen-name", w.ana, w.caio)
	w.secrets.id("area-hidden-npc", hidden.GetId())

	rules := must(m.campaigns.GetTableRules(ctx, rq(&campaignsv1.GetTableRulesRequest{CampaignId: w.campaign}))).GetRules()
	rules.HiddenAreaHits = campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_ASK
	must(m.campaigns.SetTableRules(ctx, rq(&campaignsv1.SetTableRulesRequest{CampaignId: w.campaign, Rules: rules})))

	return &areaScene{w: w, row: row, seenName: seenName, wizard: wizard, toren: toren, seen: seen, hidden: hidden, leak: areaLeak{name: hiddenName, characterID: hidden.GetId()}}
}

// beginFight starts the combat, places everyone and passes the turns until the wizard's.
func (s *areaScene) beginFight(t *testing.T) {
	t.Helper()
	ctx, w, m := t.Context(), s.w, s.w.master
	wizard, toren, seen, hidden := s.wizard, s.toren, s.seen, s.hidden
	revealed := false
	e := must(m.combat.StartEncounter(ctx, rq(&playv1.StartEncounterRequest{
		CampaignId: w.campaign, IdempotencyKey: newKey(), Name: w.secrets.public("area-encounter"),
		Participants: []*playv1.Participant{{CharacterId: seen.GetId(), Hidden: &revealed}, {CharacterId: hidden.GetId()}},
	}))).GetEncounter()
	var hiddenCombatant, casterCombatant, torenCombatant string
	for _, c := range e.GetCombatants() {
		switch c.GetCharacterId() {
		case hidden.GetId():
			hiddenCombatant = c.GetId()
		case wizard.GetId():
			casterCombatant = c.GetId()
		case toren.GetId():
			torenCombatant = c.GetId()
		}
		if c.GetKind() == playv1.CombatantKind_COMBATANT_KIND_PLAYER {
			must(m.combat.SubmitInitiative(ctx, rq(&playv1.SubmitInitiativeRequest{
				CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: c.GetId(), IdempotencyKey: newKey(),
				Roll: &playv1.SubmitInitiativeRequest_D20Face{D20Face: 12},
			})))
		}
	}
	place := func(characterID string, col, row int32) {
		for _, c := range e.GetCombatants() {
			if c.GetCharacterId() == characterID {
				must(m.combat.MoveCombatant(ctx, rq(&playv1.MoveCombatantRequest{CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: c.GetId(), IdempotencyKey: newKey(), Col: col, Row: row})))
			}
		}
	}
	place(wizard.GetId(), 3, 5)
	place(toren.GetId(), 9, 5) // inside the fireball too: a player's character, whose damage waits for the master
	place(seen.GetId(), 10, 5)
	place(hidden.GetId(), 11, 5)
	e = must(m.combat.BeginCombat(ctx, rq(&playv1.BeginCombatRequest{CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey()}))).GetEncounter()
	for range 20 { // until the wizard's turn
		cur := must(m.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter()
		if cur.GetCurrentCombatantId() == casterCombatant {
			break
		}
		must(m.combat.EndTurn(ctx, rq(&playv1.EndTurnRequest{CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey(), ExpectedCombatantId: cur.GetCurrentCombatantId(), ExpectedRound: cur.GetRound()})))
	}
	s.e, s.casterCombatant, s.torenCombatant, s.leak.combatantID = e, casterCombatant, torenCombatant, hiddenCombatant
}

// checkTheCast previews and casts as the player: nothing a player reads names the hidden creature, and the master's does.
func (s *areaScene) checkTheCast(t *testing.T) {
	t.Helper()
	ctx, w, m, e, row, leak, seenName := t.Context(), s.w, s.w.master, s.e, s.row, &s.leak, s.seenName
	casterCombatant, hiddenCombatant, players := s.casterCombatant, s.leak.combatantID, s.players()
	s.watchers = map[*person]*streamWatcher{m: w.watchStream(m), w.ana: w.watchStream(w.ana), w.caio: w.watchStream(w.caio)}

	area := func() *playv1.PreviewSpellAreaRequest {
		return &playv1.PreviewSpellAreaRequest{
			CampaignId: w.campaign, EncounterId: e.GetId(), CasterId: casterCombatant, SpellKey: row.spell, Slot: &playv1.SpellSlot{Level: row.level},
			Area: &playv1.PreviewSpellAreaRequest_Origin{Origin: &playv1.SpellOrigin{Col: 10, Row: 5}},
		}
	}

	// Before the cast: the preview names the visible creature and not the hidden one.
	preview := jsonOf(must(w.ana.combat.PreviewSpellArea(ctx, rq(area()))))
	if found := namesAny(preview, leak.needles()); len(found) > 0 {
		t.Errorf("the player's preview names %v", found)
	}
	if !strings.Contains(preview, seenName) {
		t.Errorf("the player's preview does not list the visible creature, so it cannot prove anything: %s", preview)
	}
	masterPreview := jsonOf(must(m.combat.PreviewSpellArea(ctx, rq(area()))))
	if !strings.Contains(masterPreview, hiddenCombatant) {
		t.Fatalf("the master's preview does not list the hidden creature (the positive control): %s", masterPreview)
	}

	cast := must(w.ana.combat.CastSpell(ctx, rq(&playv1.CastSpellRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), CasterId: casterCombatant, SpellKey: row.spell, Slot: &playv1.SpellSlot{Level: row.level}, IdempotencyKey: newKey(),
		Area: &playv1.CastSpellRequest_Origin{Origin: &playv1.SpellOrigin{Col: 10, Row: 5}},
	})))
	pending := must(m.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter().GetPendingHiddenReveals()
	if len(pending) != 1 {
		t.Fatalf("the master has %d questions, want 1 (the positive control: the spell hit a hidden creature)", len(pending))
	}
	leak.question = pending[0].GetId()

	if found := namesAny(jsonOf(cast), leak.needles()); len(found) > 0 {
		t.Errorf("the cast's answer to the player names %v: %s", found, jsonOf(cast))
	}
	for _, p := range players {
		if found := namesAny(s.readAll(t, p), leak.needles()); len(found) > 0 {
			t.Errorf("%s reads %v before the reveal", p.name, found)
		}
	}
	masterText := jsonOf(must(m.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))))
	if !strings.Contains(masterText, leak.combatantID) || !strings.Contains(masterText, leak.question) {
		t.Errorf("the master's combat does not name the hidden creature and the question, so the scan proves nothing")
	}

	s.cast = cast
}

// rollTheDamage has the player roll the cast's damage (one roll settles every creature in the area): the answer, the combat
// and the log of the roll name only what the player sees.
func (s *areaScene) rollTheDamage(t *testing.T) {
	t.Helper()
	ctx, w, e, cast, leak, players := t.Context(), s.w, s.e, s.cast, s.leak, s.players()
	damages := cast.GetCast().GetPendingDamages()
	if len(damages) == 0 {
		t.Fatalf("the cast has no damage to roll, so the roll proves nothing: %s", jsonOf(cast))
	}
	rolled := must(w.ana.combat.RollDamage(ctx, rq(&playv1.RollDamageRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), PendingDamageId: damages[0].GetId(), IdempotencyKey: newKey(),
		Roll: &playv1.RollDamageRequest_RollInApp{RollInApp: true},
	})))
	if found := namesAny(jsonOf(rolled), leak.needles()); len(found) > 0 {
		t.Errorf("the player's roll of the damage names %v: %s", found, jsonOf(rolled))
	}
	if len(rolled.GetCastPendingDamages()) == 0 && rolled.GetPendingDamage() == nil {
		t.Errorf("the roll answered with no damage, so it proves nothing: %s", jsonOf(rolled))
	}
	for _, p := range players {
		if found := namesAny(s.readAll(t, p), leak.needles()); len(found) > 0 {
			t.Errorf("%s reads %v after the damage was rolled", p.name, found)
		}
	}
	s.applyWhatWaits(t, rolled)
}

// applyWhatWaits has the master apply the damage that waits for him.
func (s *areaScene) applyWhatWaits(t *testing.T, rolled *playv1.RollDamageResponse) {
	t.Helper()
	ctx, w, m, e, leak, torenCombatant, players := t.Context(), s.w, s.w.master, s.e, s.leak, s.torenCombatant, s.players()
	// The master applies the damage that waited for him (the visible player's character caught by the same cast): the hidden
	// creature is in the same cast, and what the players read after the application still names nothing of it, while the
	// application is the control: it ended APPLIED, so the reads below follow it.
	var waiting string
	for _, d := range rolled.GetCastPendingDamages() {
		if d.GetTargetId() == torenCombatant && d.GetStatus() == playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_ROLLED {
			waiting = d.GetId()
		}
	}
	if waiting == "" {
		t.Fatalf("no damage waits for the master on the visible character, so the application proves nothing: %s", jsonOf(rolled))
	}
	applied := must(m.combat.ApplyPendingDamage(ctx, rq(&playv1.ApplyPendingDamageRequest{CampaignId: w.campaign, EncounterId: e.GetId(), PendingDamageId: waiting, IdempotencyKey: newKey()})))
	if applied.GetPendingDamage().GetStatus() != playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_APPLIED {
		t.Fatalf("the master's application ended with status %v, want APPLIED, so the scan after it proves nothing", applied.GetPendingDamage().GetStatus())
	}
	for _, p := range players {
		text := s.readAll(t, p)
		if found := namesAny(text, leak.needles()); len(found) > 0 {
			t.Errorf("%s reads %v after the master applied the damage", p.name, found)
		}
	}
}

// checkTheAnswerAndTheReveal has the master's log as the positive control, refuses a player's answer and reveals the creature.
func (s *areaScene) checkTheAnswerAndTheReveal(t *testing.T) {
	t.Helper()
	ctx, w, m, e, leak := t.Context(), s.w, s.w.master, s.e, s.leak
	hiddenName := leak.name
	// The positive control: the master's log of the cast does name the hidden creature.
	masterLog := jsonOf(must(m.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: e.GetId()}))))
	if !strings.Contains(masterLog, hiddenName) && !strings.Contains(masterLog, leak.combatantID) {
		t.Errorf("the master's log of the cast does not name the hidden creature, so the scan proves nothing: %s", masterLog)
	}

	// A player who answers the question gets the same refusal for the real id and for any other.
	answer := func(id string) error {
		_, err := w.ana.combat.ResolveHiddenReveal(ctx, rq(&playv1.ResolveHiddenRevealRequest{CampaignId: w.campaign, EncounterId: e.GetId(), PendingRevealId: id, Reveal: true, IdempotencyKey: newKey()}))
		return err
	}
	errReal, errFake := answer(leak.question), answer(newKey())
	if errReal == nil || errFake == nil || connect.CodeOf(errReal) != connect.CodePermissionDenied || errReal.Error() != errFake.Error() || connect.CodeOf(errFake) != connect.CodeOf(errReal) {
		t.Errorf("a player's answer: real id %v, other id %v; want the same permission_denied", errReal, errFake)
	}
	s.checkTheReveal(t)
}

// checkTheReveal has the master reveal the creature.
func (s *areaScene) checkTheReveal(t *testing.T) {
	t.Helper()
	ctx, w, m, e, cast, leak, players := t.Context(), s.w, s.w.master, s.e, s.cast, s.leak, s.players()
	// The master reveals it: the creature is on the players' map, and the line of the cast
	// still does not say it was hit.
	must(m.combat.ResolveHiddenReveal(ctx, rq(&playv1.ResolveHiddenRevealRequest{CampaignId: w.campaign, EncounterId: e.GetId(), PendingRevealId: leak.question, Reveal: true, IdempotencyKey: newKey()})))
	after := must(w.ana.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter()
	if !strings.Contains(jsonOf(after), leak.combatantID) {
		t.Errorf("the revealed creature is not in the player's combat")
	}
	for _, p := range players {
		log := must(p.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: e.GetId()})))
		for _, r := range log.GetRounds() {
			for _, en := range r.GetEntries() {
				if en.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_SPELL_CAST && strings.Contains(jsonOf(en), leak.combatantID) {
					t.Errorf("%s's line of the cast names the creature it hit after the reveal: %s", p.name, jsonOf(en))
				}
			}
		}
	}
	if strings.Contains(jsonOf(cast), leak.combatantID) {
		t.Error("the cast's answer names the creature")
	}
}

// checkTheStream ends the session and reads what each stream carried.
func (s *areaScene) checkTheStream(t *testing.T) {
	t.Helper()
	ctx, w, m, leak, watchers := t.Context(), s.w, s.w.master, s.leak, s.watchers
	// The stream: the players heard nothing that names it, and nothing of the question.
	must(m.play.EndGameSession(ctx, rq(&playv1.EndGameSessionRequest{CampaignId: w.campaign, GameSessionId: w.session})))
	for p, sw := range watchers {
		select {
		case <-sw.done:
		case <-time.After(30 * time.Second):
			t.Fatalf("%s's stream did not end", p.name)
		}
		checkOneStream(t, p, p == m, sw, leak)
	}
}

// checkOneStream reads one stream that ended: a player's names nothing of the creature and hears no question, the master's one.
func checkOneStream(t *testing.T, p *person, isMaster bool, sw *streamWatcher, leak areaLeak) {
	t.Helper()
	var pendingEvents int
	for _, ev := range sw.events {
		if eventCase(ev) == "hidden_hit_pending" {
			pendingEvents++
		}
		if isMaster {
			continue
		}
		if found := namesAny(string(mustJSON(ev)), leak.needles()); len(found) > 0 {
			t.Errorf("%s's stream carries %v: %s", p.name, found, mustJSON(ev))
		}
	}
	switch {
	case isMaster && pendingEvents != 1:
		t.Errorf("the master heard %d questions, want 1 (the positive control)", pendingEvents)
	case !isMaster && pendingEvents != 0:
		t.Errorf("%s heard of a question", p.name)
	}
}
