package leaktest

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// packNameless is the sentence of Pack Tactics with no ally's name, as the master reads it.
const packNameless = "Táticas de Matilha: um aliado está a 1,5 m do alvo e não está incapacitado"

// packRead is what one run of the wolf's bite reads: each player's answers, and the roll the master gets.
type packRead struct {
	players    map[string]string
	bite, redo string
}

// packRun has the master bite Toren with the wolf, whose ally in plain sight is the bandit. The skeleton
// (before the bandit in the order) and a hidden goblin (after it) are both hidden, and each stands at Toren's
// side or across the map.
func packRun(t *testing.T, skeletonNear, goblinNear bool) packRead {
	t.Helper()
	rt := newRollsTable(t)
	w, m := rt.world, rt.master
	ctx := t.Context()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the table: %v", r)
		}
	}()
	must(m.combat.SetCombatantHidden(ctx, rq(&playv1.SetCombatantHiddenRequest{
		CampaignId: w.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids["Esqueleto"], IdempotencyKey: newKey(), Hidden: true,
	})))
	move := func(label string, col, row int32) {
		must(m.combat.MoveCombatant(ctx, rq(&playv1.MoveCombatantRequest{
			CampaignId: w.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[label], IdempotencyKey: newKey(), Col: col, Row: row, Forced: true,
		})))
	}
	// The same calls in every run: away first, then to where this run has each one.
	move("Arbusto", 10, 13)
	move("Esqueleto", 8, 13)
	move("EscondidoA", 9, 13)
	at := func(near bool, label string, nearCol, nearRow, farCol, farRow int32) {
		if near {
			move(label, nearCol, nearRow)
			return
		}
		move(label, farCol, farRow)
	}
	at(skeletonNear, "Esqueleto", 4, 5, 8, 12)
	at(goblinNear, "EscondidoA", 2, 6, 9, 12)
	rt.toTurn("Lobo")

	var order []string
	for _, c := range rt.encounterOf(m).GetCombatants() {
		order = append(order, c.GetId())
	}
	skeleton, bandit, goblin := slices.Index(order, rt.ids["Esqueleto"]), slices.Index(order, rt.ids["Bandido"]), slices.Index(order, rt.ids["EscondidoA"])
	if skeleton < 0 || skeleton >= bandit || goblin <= bandit {
		t.Fatalf("the order = %d, %d, %d; want the skeleton, the bandit and the goblin in this order", skeleton, bandit, goblin)
	}

	key := newKey()
	strike := func() *playv1.AttackRoll {
		return rt.mustAttack(m, "Lobo", "basic:0", labelToren, []int32{12, 5}, func(r *playv1.RollAttackRequest) { r.IdempotencyKey = key }).GetRoll()
	}
	bite := strike()
	if !slices.ContainsFunc(bite.GetSources(), func(s *playv1.AdvantageSource) bool { return s.GetTextPt() == packNameless }) {
		t.Errorf("the master reads the bite's sources as %v, want %q", bite.GetSources(), packNameless)
	}
	text := func(msg proto.Message) string {
		body, err := protojson.Marshal(msg)
		if err != nil {
			t.Fatalf("marshal an answer: %v", err)
		}
		return normalizeRead(string(body))
	}
	out := packRead{players: map[string]string{}, bite: text(bite), redo: text(strike())}
	for name, p := range map[string]*person{"Ana": rt.ana, "Caio": rt.caio} {
		own := labelPens
		if p == rt.caio {
			own = labelToren
		}
		out.players[name+": the combat"] = text(rt.encounterOf(p))
		out.players[name+": the log"] = text(rt.logOf(p))
		out.players[name+": the turn options"] = text(rt.optionsOf(p, own))
	}
	out.players["the table screen"] = text(must(m.screen.GetTableScreen(ctx, rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign}))))
	return out
}

// Pack Tactics on a bite, with a hidden ally of the wolf before the one in plain sight in the order, after it,
// or away from the target: the players and the table screen read the same, and the master's roll and its retry
// are the same.
func TestPackTacticsReadsTheSameWhereverAHiddenAllyStands(t *testing.T) {
	var absent, before, after packRead
	t.Run("away", func(t *testing.T) { absent = packRun(t, false, false) })
	t.Run("before", func(t *testing.T) { before = packRun(t, true, false) })
	t.Run("after", func(t *testing.T) { after = packRun(t, false, true) })
	if t.Failed() {
		return
	}
	for name, got := range map[string]packRead{"before": before, "after": after} {
		for read, want := range absent.players {
			if got.players[read] != want {
				t.Errorf("%s, a hidden ally %s:\n%s\nwant\n%s", read, name, got.players[read], want)
			}
		}
		if got.bite != absent.bite || got.redo != absent.redo {
			t.Errorf("the master's roll, a hidden ally %s:\n%s\n%s\nwant\n%s\n%s", name, got.bite, got.redo, absent.bite, absent.redo)
		}
	}
}
