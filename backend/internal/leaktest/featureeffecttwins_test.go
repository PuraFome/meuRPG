package leaktest

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The lasting effect of a feature on a target that is immune to one of its conditions, against the same effect on a
// target it holds (#869). The skeleton is immune to poison, which only its owner and the master read: an effect of
// Prone and Poisoned gives it nothing, and an effect of Prone alone holds it. The attacker's player, another player and
// the table screen read the two the same; the master reads which is which.

// effectRead is what a table reads after the answer: by player, the skeleton's conditions, chips and cards and the
// rider's line; and the table screen.
type effectRead struct {
	reads  map[string]string
	master []string // the skeleton's conditions as the master reads them
}

func readFeatureEffect(t *testing.T, conditions []string, audience rulesv1.TableEffectAudience) effectRead {
	t.Helper()
	rt := newRollsTableFog(t, false, func(rt *rollsTable) { // no fog: the table screen sees the skeleton
		key := rt.tableRaceOf(torenRaceName, featureVenomName, []*rulesv1.TableEffect{{
			Type: "hit_rider", Frequency: "each_hit", Lasts: "end_of_holder_turn",
			HitEffect: &rulesv1.TableSpellEffect{Conditions: conditions, Visibility: audience},
		}})
		rt.changeToren(func(f *charactersv1.FullSheet) { f.RaceKey = key })
	})
	rt.toTurn(labelToren)
	rt.torenDamages(t, rt.caio, rt.torenHits(t))
	rt.encounter = rt.encounterOf(rt.master)
	mine := rt.featureOffersOf(rt.caio)
	if len(mine) != 1 {
		t.Fatalf("Caio's offers = %v, want one", mine)
	}
	answer := must(rt.caio.combat.UseHitRider(t.Context(), rq(&playv1.UseHitRiderRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), RiderId: mine[0].GetId(), Choice: playv1.HitRiderChoice_HIT_RIDER_CHOICE_APPLY, IdempotencyKey: newKey(),
	})))
	skeletonIn := func(e *playv1.Encounter, p *person) *playv1.Combatant {
		for _, c := range e.GetCombatants() {
			if c.GetId() == rt.ids["Esqueleto"] {
				return c
			}
		}
		t.Fatalf("%s does not see the skeleton", p.name)
		return nil
	}
	skeleton := func(p *person) *playv1.Combatant { return skeletonIn(rt.encounterOf(p), p) }
	out := effectRead{reads: map[string]string{}, master: skeleton(rt.master).GetConditions()}
	for _, p := range []*person{rt.caio, rt.ana} {
		s := effectOn(skeleton(p))
		for _, l := range rt.saveLines(p) {
			h := l.GetHitRider()
			s = append(s, h.GetChoice().String(), h.GetResult().String(), h.GetSourceNamePt(), "reason "+h.GetNoEffectPt())
		}
		out.reads[p.name] = strings.Join(s, "\n")
	}
	out.reads["answer"] = strings.Join(effectOn(skeletonIn(answer.GetEncounter(), rt.caio)), "\n")
	screen := must(rt.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: rt.campaign})))
	if len(screen.GetStage().GetCombat().GetLog()) == 0 {
		t.Fatal("the table screen reads no line of the combat: the positive control")
	}
	name := skeleton(rt.master).GetLabel()
	if !slices.ContainsFunc(screen.GetStage().GetCombat().GetOrder(), func(c *playv1.TvCombatant) bool { return strings.HasPrefix(c.GetName(), name) }) {
		t.Fatalf("the table screen's order has no %q, so its comparison proves nothing", name)
	}
	combat := proto.CloneOf(screen.GetStage().GetCombat())
	clearOwnIDs(combat.GetMap())
	out.reads["screen"] = combat.String()
	return out
}

// clearOwnIDs clears what each table draws of its own in the screen's map: the ids, the addresses made of them, the
// times and the revision, which is a hash over them. The points and the tokens are put in an order without the ids.
func clearOwnIDs(m *playv1.TvMap) {
	if m == nil {
		return
	}
	m.Revision = 0
	if mp := m.GetMap().GetMap(); mp != nil {
		mp.Id, mp.CampaignId, mp.CreatedAt, mp.UpdatedAt = "", "", nil, nil
		if img := mp.GetImage(); img != nil {
			img.Id, img.Url, img.ThumbnailUrl = "", "", ""
		}
	}
	for _, p := range m.GetMap().GetPoints() {
		p.Id, p.MapId, p.CreatedAt, p.UpdatedAt = "", "", nil, nil
	}
	for _, tk := range m.GetMap().GetTokens() {
		tk.MapId, tk.CharacterId, tk.CreatureId, tk.UpdatedAt = "", "", "", nil
	}
	slices.SortFunc(m.GetMap().GetPoints(), func(a, b *mapsv1.MapPoint) int { return strings.Compare(a.String(), b.String()) })
	slices.SortFunc(m.GetMap().GetTokens(), func(a, b *mapsv1.MapToken) int { return strings.Compare(a.String(), b.String()) })
	if v := m.GetVision(); v != nil {
		v.TilesPath = ""
	}
}

// effectOn is what a combatant says of the effects on it: its conditions, their names, chips and cards.
func effectOn(c *playv1.Combatant) []string {
	var s []string
	s = append(s, c.GetConditions()...)
	s = append(s, c.GetConditionNamesPt()...)
	for _, l := range c.GetEffectLabels() {
		s = append(s, "chip "+l.GetTextPt())
	}
	for _, card := range c.GetEffects() {
		s = append(s, "card "+card.GetSourceKey())
	}
	return s
}

func TestAFeaturesEffectOnAnImmuneTargetReadsAsAnyOther(t *testing.T) {
	for name, audience := range map[string]rulesv1.TableEffectAudience{
		"public": rulesv1.TableEffectAudience_TABLE_EFFECT_AUDIENCE_PUBLIC,
		"owner":  rulesv1.TableEffectAudience_TABLE_EFFECT_AUDIENCE_OWNER,
	} {
		t.Run(name, func(t *testing.T) {
			immune := readFeatureEffect(t, []string{"condition:prone", "condition:poisoned"}, audience)
			held := readFeatureEffect(t, []string{"condition:prone"}, audience)
			if slices.Contains(immune.master, "condition:prone") || !slices.Contains(held.master, "condition:prone") {
				t.Fatalf("the master reads %v and %v: the positive control", immune.master, held.master)
			}
			wantSameReads(t, immune, held, audience == rulesv1.TableEffectAudience_TABLE_EFFECT_AUDIENCE_PUBLIC)
		})
	}
}

// wantSameReads checks that each reader reads the immune target as the other, and that a public condition is read.
func wantSameReads(t *testing.T, immune, held effectRead, public bool) {
	t.Helper()
	for who, got := range immune.reads {
		if got != held.reads[who] {
			t.Errorf("%s reads of the immune target:\n%s\nand of the other:\n%s", who, got, held.reads[who])
		}
		if who != "screen" && strings.Contains(got, "condition:prone") != public {
			t.Errorf("%s reads prone = %v, want %v: the positive control", who, !public, public)
		}
	}
}
