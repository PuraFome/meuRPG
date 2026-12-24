package leaktest

import (
	"bytes"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A ghoul's claws on a creature of Ana's character (#1145): the offer is the master's, the save the server rolls is
// read by the creature's player as a character's is (the roll and the result, never the DC), another player reads the
// result alone, and neither reads the stat block.
func TestARiderOnACreatureShowsItsPlayerTheSaveNeverTheStatBlock(t *testing.T) {
	w := &world{stack: newStack(t), secrets: newSecrets(), pts: map[string]*mapsv1.MapPoint{}, puzzles: map[string]*playv1.Puzzle{}, notes: map[string]string{}}
	ctx := t.Context()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("building the fixture: %v", r)
		}
	}()
	ghoul, wolf := w.ghoulAndCreatureFight()
	m, e := w.master, w.encounter
	hit := must(m.combat.RollAttack(ctx, rq(&playv1.RollAttackRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), AttackerId: ghoul.GetId(), AttackKey: "basic:1", TargetId: wolf.GetId(),
		IdempotencyKey: newKey(), Roll: &playv1.RollAttackRequest_D20Face{D20Face: 19},
	})))
	must(m.combat.RollDamage(ctx, rq(&playv1.RollDamageRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), PendingDamageId: hit.GetPendingDamage().GetId(), IdempotencyKey: newKey(),
		Roll: &playv1.RollDamageRequest_RollInApp{RollInApp: true},
	})))
	offers := m.currentEncounter(w).GetHitRiders()
	if len(offers) != 1 || offers[0].GetSaveDc() != ghoulDC {
		t.Fatalf("the master's offers = %v, want the claws'", offers)
	}
	w.noRiderFor(t, "open")
	w.scriptD20(1)
	w.applyRider(offers[0].GetId())
	w.noRiderFor(t, "answered")
	for p, roll := range map[*person]int32{w.ana: 1, w.caio: 0} {
		w.wantRiderLine(t, p, roll)
	}
}

// noRiderFor fails when a player reads the offer, or the stat block with the combat.
func (w *world) noRiderFor(t *testing.T, when string) {
	t.Helper()
	for _, p := range []*person{w.ana, w.caio} {
		body := []byte(jsonOf(must(p.combat.GetEncounter(t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: w.campaign})))))
		if bytes.Contains(body, []byte(`"hitRiders"`)) || bytes.Contains(body, []byte("monster:ghoul#")) {
			t.Errorf("%s, %s reads the offer or the stat block: %s", when, p.name, shorten(body))
		}
	}
}

// wantRiderLine checks p reads the rider's line with the d20 (0 for none), no DC and no key of the stat block.
func (w *world) wantRiderLine(t *testing.T, p *person, d20 int32) {
	t.Helper()
	var line *playv1.CombatLogHitRider
	for _, entry := range w.logOfPerson(p) {
		if r := entry.GetHitRider(); r != nil {
			line = r
		}
	}
	if line == nil || line.GetD20() != d20 || line.GetDc() != 0 {
		t.Errorf("%s reads %v, want the d20 %d and no DC", p.name, line, d20)
	}
	body := []byte(jsonOf(must(p.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId()})))))
	if bytes.Contains(body, []byte("monster:ghoul#")) {
		t.Errorf("%s's log names the stat block's action: %s", p.name, shorten(body))
	}
}

// ghoulAndCreatureFight builds a session with a fight with no map: Ana's and Caio's fighters, a wolf of Ana's and a
// ghoul on turn.
func (w *world) ghoulAndCreatureFight() (ghoul, wolf *playv1.Combatant) {
	ctx := w.t.Context()
	w.buildPeople()
	m := w.master
	w.session = must(m.play.StartGameSession(ctx, rq(&playv1.StartGameSessionRequest{CampaignId: w.campaign}))).GetGameSession().GetId()
	for _, p := range []struct {
		who  *person
		name string
	}{{w.ana, "Pensantus"}, {w.caio, "Toren"}} {
		c := must(p.who.characters.CreateCharacter(ctx, rq(&charactersv1.CreateCharacterRequest{
			CampaignId: w.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, Name: p.name,
			Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
				BaseScores: &rulesv1.AbilityScores{Strength: 14, Dexterity: 14, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 10},
				RaceKey:    "race:human", Classes: []*charactersv1.ClassLevel{{ClassKey: "class:fighter", Level: 3}},
			}}},
		}))).GetCharacter()
		if p.who == w.ana {
			w.pens = c
		} else {
			w.toren = c
		}
	}
	w.giveTableCreature(w.pens, "monster:wolf")
	e := must(m.combat.StartEncounter(ctx, rq(&playv1.StartEncounterRequest{
		CampaignId: w.campaign, IdempotencyKey: newKey(), Name: "Cripta", Mode: playv1.EncounterMode_ENCOUNTER_MODE_THEATRE,
		MonstersHidden: new(false),
		Monsters:       []*playv1.MonsterGroup{{CreatureKey: "monster:ghoul", Count: 1}},
	}))).GetEncounter()
	for _, c := range e.GetCombatants() {
		if c.Initiative == nil {
			must(m.combat.SubmitInitiative(ctx, rq(&playv1.SubmitInitiativeRequest{
				CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: c.GetId(), IdempotencyKey: newKey(),
				Roll: &playv1.SubmitInitiativeRequest_D20Face{D20Face: 10},
			})))
		}
	}
	must(m.combat.BeginCombat(ctx, rq(&playv1.BeginCombatRequest{CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey()})))
	w.encounter = m.currentEncounter(w)
	for _, c := range w.encounter.GetCombatants() {
		switch {
		case c.GetKind() == playv1.CombatantKind_COMBATANT_KIND_CREATURE:
			wolf = c
		case c.GetBestiaryCreatureKey() == "monster:ghoul":
			ghoul = c
		}
	}
	if ghoul == nil || wolf == nil {
		w.t.Fatalf("the fight lacks the ghoul or the creature: %v", w.encounter.GetCombatants())
	}
	for range 10 {
		cur := m.currentEncounter(w)
		if cur.GetCurrentCombatantId() == ghoul.GetId() {
			break
		}
		must(m.combat.EndTurn(ctx, rq(&playv1.EndTurnRequest{CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey(), ExpectedCombatantId: cur.GetCurrentCombatantId(), ExpectedRound: cur.GetRound()})))
	}
	return ghoul, wolf
}
