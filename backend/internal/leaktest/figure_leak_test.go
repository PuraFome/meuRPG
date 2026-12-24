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

// figureTable is the rolls table with Ana's guard and roper on it.
type figureTable struct{ *rollsTable }

func newFigureTable(t *testing.T) figureTable {
	t.Helper()
	f := figureTable{newRollsTableWith(t, func(rt *rollsTable) {
		for name, key := range map[string]string{figureGuard: "monster:guard", figureRoper: "monster:roper"} {
			must(rt.master.characters.GiveCreature(rt.t.Context(), rq(&charactersv1.GiveCreatureRequest{
				CampaignId: rt.campaign, CharacterId: rt.pens.GetId(), MonsterKey: key, Name: name,
			})))
		}
	})}
	f.encounter = f.encounterOf(f.master)
	f.move(figureGuard, 5, 5) // next to the skeleton
	f.move("Lobo", 5, 7)      // past the spear's melee reach
	f.move(figureRoper, 8, 8)
	return f
}

func (f figureTable) move(label string, col, row int32) {
	must(f.master.combat.MoveCombatant(f.t.Context(), rq(&playv1.MoveCombatantRequest{
		CampaignId: f.campaign, EncounterId: f.encounter.GetId(), CombatantId: f.ids[label], IdempotencyKey: newKey(), Col: col, Row: row, Forced: true,
	})))
}

func (f figureTable) optionsOf(p *person, label string) reply {
	return p.call(playv1connect.CombatServiceGetTurnOptionsProcedure, &playv1.GetTurnOptionsRequest{CampaignId: f.campaign, EncounterId: f.encounter.GetId(), CombatantId: f.ids[label]})
}

// linesAreTheMasters checks the attack line and its targets, on the guard's turn.
func (f figureTable) linesAreTheMasters(t *testing.T) {
	t.Helper()
	f.toTurn(figureGuard)
	master := f.optionsOf(f.master, figureGuard)
	for _, field := range figureFields[:4] {
		if !bytes.Contains(master.body, field) {
			t.Fatalf("the master's options hold no %s: the rest proves nothing: %d %s", field, master.status, shorten(master.body))
		}
	}
	if r := f.optionsOf(f.ana, figureGuard); !r.ok() || holdsAFigure(r.body) {
		t.Errorf("Ana reads her guard's options with a figure: %d %s", r.status, shorten(r.body))
	}
	if r := f.optionsOf(f.caio, figureGuard); r.ok() || holdsAFigure(r.body) {
		t.Errorf("Caio reads the guard's options: %d %s", r.status, shorten(r.body))
	}
}

// damageIsTheMasters checks the pending damage: the master picks the two hands, and Ana's next hit rolls them without
// reading which.
func (f figureTable) damageIsTheMasters(t *testing.T) {
	t.Helper()
	two := rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_TWO_HANDS
	f.mustAttack(f.master, figureGuard, "monster:guard#spear", "Esqueleto", []int32{1}, func(r *playv1.RollAttackRequest) { r.Figure = &two })
	f.endTurn(f.master)
	f.toTurn(figureGuard)
	hit := f.mustAttack(f.ana, figureGuard, "monster:guard#spear", "Esqueleto", []int32{20}, nil)
	if hit.GetPendingDamage().GetDiceSides() != 8 {
		t.Fatalf("Ana's hit = %v, want the d8 of two hands", hit.GetPendingDamage())
	}
	if body := []byte(jsonOf(hit)); holdsAFigure(body) {
		t.Errorf("Ana's answer holds the figure: %s", shorten(body))
	}
	if r := f.optionsOf(f.master, figureGuard); !bytes.Contains(r.body, []byte("DAMAGE_FIGURE_KIND_TWO_HANDS")) {
		t.Fatalf("the master's pending damage holds no figure: %s", shorten(r.body))
	}
	if r := f.optionsOf(f.ana, figureGuard); !r.ok() || holdsAFigure(r.body) {
		t.Errorf("Ana reads the figure of the damage: %d %s", r.status, shorten(r.body))
	}
}

// emptyOfferIsTheMasters checks the offer of a hit with no damage, of a creature Ana holds.
func (f figureTable) emptyOfferIsTheMasters(t *testing.T) {
	t.Helper()
	f.toTurn(figureRoper) // the guard's damage still open is dropped
	res := f.mustAttack(f.ana, figureRoper, "monster:roper#tendril", "Esqueleto", []int32{20}, nil)
	if res.GetPendingDamage() != nil {
		t.Errorf("the tendril answers a damage: %v", res.GetPendingDamage())
	}
	offers := []byte(`"hitRiders"`)
	encounterOf := func(p *person) reply {
		return p.call(playv1connect.CombatServiceGetEncounterProcedure, &playv1.GetEncounterRequest{CampaignId: f.campaign})
	}
	if r := encounterOf(f.master); !bytes.Contains(r.body, offers) {
		t.Fatalf("the master reads no offer: the rest proves nothing: %s", shorten(r.body))
	}
	for _, p := range []*person{f.ana, f.caio} {
		if r := encounterOf(p); !r.ok() || bytes.Contains(r.body, offers) || holdsAFigure(r.body) {
			t.Errorf("%s reads the offer or a figure: %d %s", p.name, r.status, shorten(r.body))
		}
	}
	screen := []byte(jsonOf(must(f.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: f.campaign})))))
	if bytes.Contains(screen, offers) || holdsAFigure(screen) {
		t.Errorf("the table screen carries the offer or a figure: %s", shorten(screen))
	}
}

func TestTheDamageFiguresAndTheOfferOfAHitWithNoDamageAreTheMasters(t *testing.T) {
	f := newFigureTable(t)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the table: %v", r)
		}
	}()
	f.linesAreTheMasters(t)
	f.damageIsTheMasters(t)
	f.emptyOfferIsTheMasters(t)
}
