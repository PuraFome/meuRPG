package leaktest

import (
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A creature that leaves a fight out of a player's sight changes nothing that player reads of the lines they hold (#1662, RN-10).

// unseenArea is Ana's area spell on a fog map: it catches the creature A, which she sees, and the creature B, behind a
// stretch of wall, which she does not.
type unseenArea struct {
	*world
	encounter string
	ids       map[string]string
}

func newUnseenArea(t *testing.T) *unseenArea {
	t.Helper()
	z := unseenAreaMap(t)
	z.beginAndCast(t, z.unseenAreaCombatants(t))
	return z
}

// unseenAreaMap is the fog map with its stretch of wall, in a running session.
func unseenAreaMap(t *testing.T) *unseenArea {
	t.Helper()
	w := &world{stack: newStack(t), secrets: newSecrets(), pts: map[string]*mapsv1.MapPoint{}, puzzles: map[string]*playv1.Puzzle{}, notes: map[string]string{}}
	z := &unseenArea{world: w, ids: map[string]string{}}
	ctx := t.Context()
	w.buildPeople()
	m := w.master
	img := w.image("unseen-area-map", 240, 160)
	w.fogMap = must(m.maps.CreateMap(ctx, rq(&mapsv1.CreateMapRequest{CampaignId: w.campaign, Name: "Caverna", ImageId: img}))).GetMap().GetId()
	must(m.maps.SetMapRevealed(ctx, rq(&mapsv1.SetMapRevealedRequest{CampaignId: w.campaign, MapId: w.fogMap, Revealed: true})))
	must(m.maps.SetMapGrid(ctx, rq(&mapsv1.SetMapGridRequest{CampaignId: w.campaign, MapId: w.fogMap, Columns: 24})))
	w.paint(w.fogMap, mapsv1.MapLayer_MAP_LAYER_WALL, 1, [][2]int32{{8, 1}, {8, 2}, {8, 3}})
	must(m.maps.SetMapFog(ctx, rq(&mapsv1.SetMapFogRequest{CampaignId: w.campaign, MapId: w.fogMap, FogEnabled: new(true), GroupVision: new(false), BaseLight: mapsv1.LightLevel_LIGHT_LEVEL_DIM.Enum()})))
	w.session = must(m.play.StartGameSession(ctx, rq(&playv1.StartGameSessionRequest{CampaignId: w.campaign}))).GetGameSession().GetId()
	must(m.play.SetCurrentMap(ctx, rq(&playv1.SetCurrentMapRequest{CampaignId: w.campaign, MapId: w.fogMap})))
	return z
}

// unseenAreaCombatants makes Ana's wizard, Caio's and the two creatures, by their symbols.
func (z *unseenArea) unseenAreaCombatants(t *testing.T) map[string]*charactersv1.Character {
	t.Helper()
	w, m, ctx := z.world, z.master, t.Context()
	spells := []string{"spell:fireball"}
	wizard := must(w.ana.characters.CreateCharacter(ctx, rq(&charactersv1.CreateCharacterRequest{
		CampaignId: w.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, Name: "Pensantus",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: w.fullSheet("class:wizard", "race:gnome", 5).GetFull().GetBaseScores(), RaceKey: "race:gnome",
			Classes: []*charactersv1.ClassLevel{{ClassKey: "class:wizard", Level: 5}}, KnownSpellKeys: spells, PreparedSpellKeys: spells,
		}}},
	}))).GetCharacter()
	chars := map[string]*charactersv1.Character{"ana": wizard, "caio": w.pc(w.caio, "Vael", "race:gnome")}
	for sym, name := range map[string]string{"A": "Zorvak", "B": "Quimbul"} {
		chars[sym] = must(m.characters.CreateCharacter(ctx, rq(&charactersv1.CreateCharacterRequest{
			CampaignId: w.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_MINION, Name: name,
			Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Basic{Basic: &charactersv1.BasicSheet{HitPointsMax: 200, ArmorClass: 12, SpeedFt: 30}}},
		}))).GetCharacter()
	}
	return chars
}

// beginAndCast starts the fight, places everyone, passes to Ana's turn and has her cast and roll the damage.
func (z *unseenArea) beginAndCast(t *testing.T, chars map[string]*charactersv1.Character) {
	t.Helper()
	w, m, ctx := z.world, z.master, t.Context()
	participants := []*playv1.Participant{{CharacterId: chars["A"].GetId(), Hidden: new(false)}, {CharacterId: chars["B"].GetId(), Hidden: new(false)}}
	e := must(m.combat.StartEncounter(ctx, rq(&playv1.StartEncounterRequest{CampaignId: w.campaign, IdempotencyKey: newKey(), Name: "Caverna", Participants: participants}))).GetEncounter()
	z.encounter = e.GetId()
	squares := map[string][2]int32{"ana": {3, 3}, "caio": {20, 12}, "A": {10, 7}, "B": {10, 3}}
	for _, c := range e.GetCombatants() {
		for sym, ch := range chars {
			if c.GetCharacterId() != ch.GetId() {
				continue
			}
			z.ids[sym] = c.GetId()
			if c.GetKind() == playv1.CombatantKind_COMBATANT_KIND_PLAYER {
				must(m.combat.SubmitInitiative(ctx, rq(&playv1.SubmitInitiativeRequest{
					CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: c.GetId(), IdempotencyKey: newKey(),
					Roll: &playv1.SubmitInitiativeRequest_D20Face{D20Face: 12},
				})))
			}
			w.placeForced(m, e.GetId(), placement{c.GetId(), squares[sym][0], squares[sym][1]})
		}
	}
	must(m.combat.BeginCombat(ctx, rq(&playv1.BeginCombatRequest{CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey()})))
	z.passToAna(t)
	if !w.sees(w.ana, z.ids["A"]) || w.sees(w.ana, z.ids["B"]) {
		t.Fatal("Ana must see A and not B")
	}
	cast := must(w.ana.combat.CastSpell(ctx, rq(&playv1.CastSpellRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), CasterId: z.ids["ana"], SpellKey: "spell:fireball", Slot: &playv1.SpellSlot{Level: 3}, IdempotencyKey: newKey(),
		Area: &playv1.CastSpellRequest_Origin{Origin: &playv1.SpellOrigin{Col: 10, Row: 5}},
	})))
	must(w.ana.combat.RollDamage(ctx, rq(&playv1.RollDamageRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), PendingDamageId: cast.GetCast().GetPendingDamages()[0].GetId(), IdempotencyKey: newKey(),
		Roll: &playv1.RollDamageRequest_RollInApp{RollInApp: true},
	})))
	master := jsonOf(z.sinceSeq(t, w.master, 0))
	for _, sym := range []string{"A", "B"} {
		if namesAny(master, []string{z.ids[sym]}) == nil {
			t.Fatalf("the master's log does not name %s: the spell did not catch it", sym)
		}
	}
}

// passToAna ends turns until the wizard's.
func (z *unseenArea) passToAna(t *testing.T) {
	t.Helper()
	w, m, ctx := z.world, z.master, t.Context()
	for range 20 { // until the wizard's turn
		cur := must(m.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter()
		if cur.GetCurrentCombatantId() == z.ids["ana"] {
			break
		}
		must(m.combat.EndTurn(ctx, rq(&playv1.EndTurnRequest{CampaignId: w.campaign, EncounterId: z.encounter, IdempotencyKey: newKey(), ExpectedCombatantId: cur.GetCurrentCombatantId(), ExpectedRound: cur.GetRound()})))
	}
}

func (z *unseenArea) sinceSeq(t *testing.T, p *person, since int64) *playv1.ListCombatLogResponse {
	t.Helper()
	return must(p.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.encounter, SinceSeq: since})))
}

func TestTheSinceSeqAfterAnUnseenTargetOfAnAreaSpellLeaves(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		gone string
		full bool // Ana's line names who left
	}{{"B", false}, {"A", true}} {
		t.Run(tc.gone, func(t *testing.T) {
			t.Parallel()
			z := newUnseenArea(t)
			since := z.sinceSeq(t, z.ana, 0).GetLastSeq()
			before := z.sinceSeq(t, z.ana, since)
			if before.GetFull() {
				t.Fatal("Ana's answer is the whole log before anyone leaves: the row checks nothing")
			}
			must(z.master.combat.RemoveCombatant(t.Context(), rq(&playv1.RemoveCombatantRequest{
				CampaignId: z.campaign, EncounterId: z.encounter, CombatantId: z.ids[tc.gone], IdempotencyKey: newKey(),
			})))
			after := z.sinceSeq(t, z.ana, since)
			if after.GetFull() != tc.full {
				t.Errorf("Ana's answer has full = %t, want %t", after.GetFull(), tc.full)
			}
			if !tc.full && !proto.Equal(after, before) {
				t.Errorf("Ana reads:\n%s\nwant what she read before:\n%s", jsonOf(after), jsonOf(before))
			}
		})
	}
}

// The same for the line of an effect on a creature Ana does not see and one she sees.
func TestTheSinceSeqAfterAnUnseenTargetOfAnEffectLeaves(t *testing.T) {
	t.Parallel()
	z := newEffTable(t, false)
	z.castKey("spell:bless", "ana", []string{"B", "A"}, playv1.EffectAudience_EFFECT_AUDIENCE_ALL, 10)
	if got := z.log(z.master); !slices.ContainsFunc(entriesIn(got), func(e *playv1.CombatLogEntry) bool { return e.GetTargetId() == z.ids["B"] }) {
		t.Fatal("B is not the line's first target: the row checks nothing")
	}
	since := z.log(z.ana).GetLastSeq()
	read := func() *playv1.ListCombatLogResponse {
		return must(z.ana.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId(), SinceSeq: since})))
	}
	before := read()
	if before.GetFull() {
		t.Fatal("Ana's answer is the whole log before anyone leaves: the row checks nothing")
	}
	if !slices.ContainsFunc(entriesIn(z.log(z.ana)), func(e *playv1.CombatLogEntry) bool { return e.GetTargetId() == z.ids["A"] }) {
		t.Fatal("Ana does not hold the effect's line, on A alone: the row checks nothing")
	}
	z.remove("B")
	if after := read(); !proto.Equal(after, before) {
		t.Errorf("Ana reads:\n%s\nwant what she read before:\n%s", jsonOf(after), jsonOf(before))
	}
}

func entriesIn(log *playv1.ListCombatLogResponse) (out []*playv1.CombatLogEntry) {
	for _, r := range log.GetRounds() {
		out = append(out, r.GetEntries()...)
	}
	return out
}

// heardRemoving opens the two players' streams, runs write and ends the session: the kinds of event each of them got.
func (z *effTable) heardRemoving(t *testing.T, write func()) (heard [2]string) {
	t.Helper()
	z.hints.Settle(t)
	watchers := []*streamWatcher{z.watchStream(z.ana), z.watchStream(z.caio)}
	write()
	must(z.master.play.EndGameSession(t.Context(), rq(&playv1.EndGameSessionRequest{CampaignId: z.campaign, GameSessionId: z.session})))
	for i, sw := range watchers {
		select {
		case <-sw.done:
		case <-time.After(30 * time.Second):
			t.Fatalf("%s's stream did not end with the session", sw.p.name)
		}
		heard[i] = gameHints(sw.since(1))
	}
	return heard
}

// A hidden creature that leaves while it holds an effect on a creature no player sees: the players hear what they hear for a
// hidden creature that leaves holding nothing.
func TestAHiddenLeaversEffectOnAnUnseenCreatureIsNotHinted(t *testing.T) {
	t.Parallel()
	heard := func(t *testing.T, holds bool) [2]string {
		t.Helper()
		z := newEffTable(t, false)
		z.hide("B", true) // where it stands, Caio sees the square
		if holds {
			z.castFrom("spell:bless", "B", []string{"C"}, 10)
		}
		for _, p := range []*person{z.ana, z.caio} {
			if z.sees(p, z.ids["C"]) {
				t.Fatalf("%s sees C: the row checks nothing", p.name)
			}
		}
		return z.heardRemoving(t, func() {
			z.remove("B")
			if holds && !slices.ContainsFunc(entriesIn(z.log(z.master)), func(e *playv1.CombatLogEntry) bool {
				return e.GetEffect().GetChange() == playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_ENDED
			}) {
				t.Error("the master reads no line of the effect's end: the row checks nothing")
			}
		})
	}
	if with, without := heard(t, true), heard(t, false); with != without {
		t.Errorf("Ana and Caio heard %q, want %q", with, without)
	}
}

// The master sends the removal of a hidden creature again, with the same key: the players hear nothing of the log.
func TestARetriedRemovalOfAHiddenCreatureGivesAPlayerNoLogHint(t *testing.T) {
	t.Parallel()
	z := newEffTable(t, false)
	z.hide("B", true)
	req := &playv1.RemoveCombatantRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.ids["B"], IdempotencyKey: newKey()}
	must(z.master.combat.RemoveCombatant(t.Context(), rq(req)))
	heard := z.heardRemoving(t, func() {
		must(z.master.combat.RemoveCombatant(t.Context(), rq(req)))
		if !slices.ContainsFunc(entriesIn(z.log(z.master)), func(e *playv1.CombatLogEntry) bool {
			return e.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_COMBATANT_LEFT && e.GetActorLabel() == z.label["B"] && e.GetHidden()
		}) {
			t.Error("the master reads no hidden line of who left")
		}
	})
	for i, got := range heard {
		if strings.Contains(got, "combat_log_changed") {
			t.Errorf("player %d heard %q, want no combat_log_changed", i, got)
		}
	}
}

// The same retry when the creature held an effect: on Ana's character, both players hear again that the combat changed; on a creature
// no player sees, they hear what they hear for one that held nothing.
func TestARetriedRemovalOfAHiddenCreatureTellsWhatItsEffectsEndTells(t *testing.T) {
	t.Parallel()
	retried := func(t *testing.T, on ...string) [2]string {
		t.Helper()
		z := newEffTable(t, false)
		z.hide("B", true)
		if len(on) > 0 {
			z.castFrom("spell:bless", "B", on, 10)
		}
		req := &playv1.RemoveCombatantRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.ids["B"], IdempotencyKey: newKey()}
		must(z.master.combat.RemoveCombatant(t.Context(), rq(req)))
		return z.heardRemoving(t, func() { must(z.master.combat.RemoveCombatant(t.Context(), rq(req))) })
	}
	nothing := retried(t)
	if got := retried(t, "C"); got != nothing {
		t.Errorf("an effect on a creature nobody sees: Ana and Caio heard %q, want %q", got, nothing)
	}
	for i, got := range retried(t, "ana") {
		if !strings.Contains(got, "encounter_changed") {
			t.Errorf("an effect on Ana's character: player %d heard %q, want encounter_changed", i, got)
		}
	}
}
