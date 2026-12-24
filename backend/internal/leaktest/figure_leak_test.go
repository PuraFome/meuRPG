package leaktest

import (
	"bytes"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The damage figures of a stat block's attack and the offer of a hit with no damage are the master's (#1034). Ana's
// character holds the creatures, so that she plays them and reads their attacks and damage: what she is refused here is
// held back by a gate of its own, and not only by the refusal of another player's combatant. Caio and the table screen
// read none of it.

const (
	figureGuard = "Guarda Fiel"
	figureRoper = "Roper Fiel"
)

// figureFields are the names of the figures in an answer: the attack line's, the target's and the pending damage's.
var figureFields = [][]byte{[]byte(`"figures"`), []byte(`"figureInForce"`), []byte(`"appFigure"`), []byte(`"thrownFigure"`), []byte(`DAMAGE_FIGURE_KIND`)}

func holdsAFigure(body []byte) bool {
	for _, f := range figureFields {
		if bytes.Contains(body, f) {
			return true
		}
	}
	return false
}

func TestTheDamageFiguresAndTheOfferOfAHitWithNoDamageAreTheMasters(t *testing.T) {
	rt := newRollsTableWith(t, func(rt *rollsTable) {
		for name, key := range map[string]string{figureGuard: "monster:guard", figureRoper: "monster:roper"} {
			must(rt.master.characters.GiveCreature(rt.t.Context(), rq(&charactersv1.GiveCreatureRequest{
				CampaignId: rt.campaign, CharacterId: rt.pens.GetId(), MonsterKey: key, Name: name,
			})))
		}
	})
	w, m, ana, caio := rt.world, rt.master, rt.ana, rt.caio
	ctx := t.Context()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the table: %v", r)
		}
	}()
	rt.encounter = rt.encounterOf(m)
	move := func(label string, col, row int32) {
		must(m.combat.MoveCombatant(ctx, rq(&playv1.MoveCombatantRequest{
			CampaignId: w.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[label], IdempotencyKey: newKey(), Col: col, Row: row, Forced: true,
		})))
	}
	move(figureGuard, 5, 5) // next to the skeleton
	move("Lobo", 5, 7)      // past the spear's melee reach
	move(figureRoper, 8, 8)
	optionsOf := func(p *person, label string) reply {
		return p.call(playv1connect.CombatServiceGetTurnOptionsProcedure, &playv1.GetTurnOptionsRequest{CampaignId: w.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[label]})
	}
	screen := func() []byte {
		return []byte(jsonOf(must(m.screen.GetTableScreen(ctx, rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign})))))
	}

	// The attack line and its targets: the master's alone, Ana's creature or not.
	rt.toTurn(figureGuard)
	master := optionsOf(m, figureGuard)
	for _, field := range figureFields[:4] {
		if !bytes.Contains(master.body, field) {
			t.Fatalf("the master's options hold no %s: the rest proves nothing: %d %s", field, master.status, shorten(master.body))
		}
	}
	if r := optionsOf(ana, figureGuard); !r.ok() || holdsAFigure(r.body) {
		t.Errorf("Ana reads her guard's options with a figure: %d %s", r.status, shorten(r.body))
	}
	if r := optionsOf(caio, figureGuard); r.ok() || holdsAFigure(r.body) {
		t.Errorf("Caio reads the guard's options: %d %s", r.status, shorten(r.body))
	}

	// The pending damage: the master picks the two hands, and Ana's next hit rolls them without reading which.
	two := rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_TWO_HANDS
	rt.mustAttack(m, figureGuard, "monster:guard#spear", "Esqueleto", []int32{1}, func(r *playv1.RollAttackRequest) { r.Figure = &two })
	rt.endTurn(m)
	rt.toTurn(figureGuard)
	hit := rt.mustAttack(ana, figureGuard, "monster:guard#spear", "Esqueleto", []int32{20}, nil)
	if hit.GetPendingDamage().GetDiceSides() != 8 {
		t.Fatalf("Ana's hit = %v, want the d8 of two hands", hit.GetPendingDamage())
	}
	if body := []byte(jsonOf(hit)); holdsAFigure(body) {
		t.Errorf("Ana's answer holds the figure: %s", shorten(body))
	}
	if r := optionsOf(m, figureGuard); !bytes.Contains(r.body, []byte("DAMAGE_FIGURE_KIND_TWO_HANDS")) {
		t.Fatalf("the master's pending damage holds no figure: %s", shorten(r.body))
	}
	if r := optionsOf(ana, figureGuard); !r.ok() || holdsAFigure(r.body) {
		t.Errorf("Ana reads the figure of the damage: %d %s", r.status, shorten(r.body))
	}

	// The offer of a hit with no damage, of a creature Ana holds: the master's alone.
	rt.toTurn(figureRoper) // the guard's damage still open is dropped
	res := rt.mustAttack(ana, figureRoper, "monster:roper#tendril", "Esqueleto", []int32{20}, nil)
	if res.GetPendingDamage() != nil {
		t.Errorf("the tendril answers a damage: %v", res.GetPendingDamage())
	}
	offers := []byte(`"hitRiders"`)
	encounterOf := func(p *person) reply {
		return p.call(playv1connect.CombatServiceGetEncounterProcedure, &playv1.GetEncounterRequest{CampaignId: w.campaign})
	}
	if r := encounterOf(m); !bytes.Contains(r.body, offers) {
		t.Fatalf("the master reads no offer: the rest proves nothing: %s", shorten(r.body))
	}
	for _, p := range []*person{ana, caio} {
		if r := encounterOf(p); !r.ok() || bytes.Contains(r.body, offers) || holdsAFigure(r.body) {
			t.Errorf("%s reads the offer or a figure: %d %s", p.name, r.status, shorten(r.body))
		}
	}
	if body := screen(); bytes.Contains(body, offers) || holdsAFigure(body) {
		t.Errorf("the table screen carries the offer or a figure: %s", shorten(body))
	}
}
