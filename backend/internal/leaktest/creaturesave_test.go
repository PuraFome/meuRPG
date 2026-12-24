package leaktest

import (
	"bytes"
	"testing"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Hideous Laughter asks a creature of Ana's character its save again when a ghoul hurts it (#1145): the save is the
// master's to roll, so nobody else is asked it nor reads its DC, on the page and on the table's screen, whether the
// ghoul is seen or hidden.
func TestTheSaveDamageAsksOfACreatureIsTheMastersAlone(t *testing.T) {
	for name, hidden := range map[string]bool{"a ghoul all see": false, "a hidden ghoul": true} {
		t.Run(name, func(t *testing.T) {
			w := &world{stack: newStack(t), secrets: newSecrets(), pts: map[string]*mapsv1.MapPoint{}, puzzles: map[string]*playv1.Puzzle{}, notes: map[string]string{}}
			w.hurtLaughingCreature(hidden)
			m := w.master
			if windowOfKind(m, w, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) == nil {
				t.Fatal("the damage asks no save of the creature: the control is missing")
			}
			for _, p := range []*person{w.ana, w.caio} {
				if got := windowOfKind(p, w, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); got != nil {
					t.Errorf("%s is asked the creature's save: %v", p.name, got)
				}
			}
			screen := []byte(jsonOf(must(m.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign})))))
			if bytes.Contains(screen, []byte("EFFECT_SAVE")) || bytes.Contains(screen, []byte("effectSave")) {
				t.Errorf("the table's screen shows the creature's save: %s", shorten(screen))
			}
		})
	}
}

// hurtLaughingCreature has the ghoul, hidden or not, hurt the wolf of Ana's character, which is under Hideous Laughter.
func (w *world) hurtLaughingCreature(hidden bool) {
	w.t.Helper()
	ctx := w.t.Context()
	defer func() {
		if r := recover(); r != nil {
			w.t.Fatalf("building the fixture: %v", r)
		}
	}()
	ghoul, wolf := w.ghoulAndCreatureFight()
	m, e := w.master, w.encounter
	must(m.combat.SetCombatantHidden(ctx, rq(&playv1.SetCombatantHiddenRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: ghoul.GetId(), IdempotencyKey: newKey(), Hidden: hidden,
	})))
	must(m.lasting.AddLastingEffect(ctx, rq(&playv1.AddLastingEffectRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey(), CatalogKey: "spell:hideous-laughter", TargetIds: []string{wolf.GetId()},
		Duration: &playv1.EffectDurationChoice{Kind: playv1.EffectDurationKind_EFFECT_DURATION_KIND_ROUNDS, Rounds: 10, AnchorCombatantId: wolf.GetId()},
	})))
	hit := must(m.combat.RollAttack(ctx, rq(&playv1.RollAttackRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), AttackerId: ghoul.GetId(), AttackKey: "basic:1", TargetId: wolf.GetId(),
		IdempotencyKey: newKey(), D20Faces: []int32{19, 19},
	})))
	must(m.combat.RollDamage(ctx, rq(&playv1.RollDamageRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), PendingDamageId: hit.GetPendingDamage().GetId(), IdempotencyKey: newKey(),
		Roll: &playv1.RollDamageRequest_TypedSum{TypedSum: 4},
	})))
}
