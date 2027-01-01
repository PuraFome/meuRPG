package leaktest

import (
	"slices"
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master ends something hidden in a running fight and takes the end back with "Desfazer": the players read, and
// their streams hear, what they do in a world where there was nothing to end (RN-10, #2139).

// hiddenEnd is one thing hidden from the players and the press that ends it.
type hiddenEnd struct {
	opts  effOptions
	add   func(z *effTable) (effectID string) // the master's effect nobody else reads
	press func(z *effTable, effectID string)
}

// addHidden puts an effect of the catalog, hidden from the players, on the target.
func (z *effTable) addHidden(key, target, caster string, kind playv1.EffectDurationKind) string {
	z.t.Helper()
	req := &playv1.AddLastingEffectRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), IdempotencyKey: newKey(), CatalogKey: key, TargetIds: []string{z.ids[target]},
		PlayerVisible: new(false), Audience: playv1.EffectAudience_EFFECT_AUDIENCE_ALL,
		Duration: &playv1.EffectDurationChoice{Kind: kind},
	}
	if kind == playv1.EffectDurationKind_EFFECT_DURATION_KIND_ROUNDS {
		req.Duration.Rounds, req.Duration.AnchorCombatantId = 10, z.ids["ana"]
	}
	if caster != "" {
		req.CasterId = z.ids[caster]
	}
	must(z.master.lasting.AddLastingEffect(z.t.Context(), rq(req)))
	held := must(z.master.lasting.ListLastingEffects(z.t.Context(), rq(&playv1.ListLastingEffectsRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()}))).GetEffects()
	i := slices.IndexFunc(held, func(f *playv1.LastingEffect) bool { return f.GetSourceKey() == key })
	if i < 0 {
		z.t.Fatalf("%s on %s made no effect", key, target)
	}
	return held[i].GetId()
}

// pressAndUndo presses, and takes the press back with "Desfazer", which must offer it.
func (z *effTable) pressAndUndo(t *testing.T, press func()) {
	t.Helper()
	prior := z.log(z.master).GetUndoableEventId()
	press()
	if got := z.log(z.master).GetUndoableEventId(); got == "" || got == prior {
		t.Fatalf("after the press the master is offered %q (before it, %q), want the press", got, prior)
	}
	z.undoLast()
}

// hiddenEndReads is what the players read and heard in a world with the hidden effect, ended and taken back, or in one
// with no effect at all.
func hiddenEndReads(t *testing.T, row hiddenEnd, acts bool) (got removalReads) {
	t.Helper()
	z := newEffTableWith(t, row.opts)
	z.tableScreenOfTheCombat(t)
	var id string
	if acts {
		id = row.add(z)
	}
	since := map[*person]int64{z.ana: z.log(z.ana).GetLastSeq(), z.caio: z.log(z.caio).GetLastSeq()}
	got.unshown = map[string]string{}
	got.heard = z.heardRemoving(t, func() {
		if acts {
			z.pressAndUndo(t, func() { row.press(z, id) })
		}
		z.playersAnswers(t, since, got.unshown)
	})
	return got
}

func pressEndOfEffect(scope playv1.EffectEndScope) func(z *effTable, id string) {
	return func(z *effTable, id string) {
		must(z.master.lasting.EndLastingEffect(z.t.Context(), rq(&playv1.EndLastingEffectRequest{
			CampaignId: z.campaign, EncounterId: z.enc.GetId(), IdempotencyKey: newKey(), EffectId: id, Scope: scope,
		})))
	}
}

func TestTheEndOfAHiddenEffectAndItsUndoReadLikeNothingToThePlayers(t *testing.T) {
	t.Parallel()
	const key = "spell:longstrider"
	rounds, held := playv1.EffectDurationKind_EFFECT_DURATION_KIND_ROUNDS, playv1.EffectDurationKind_EFFECT_DURATION_KIND_CONCENTRATION
	fixed, hidden := effOptions{fixedOrder: true}, effOptions{fixedOrder: true, hideB: true}
	onA := func(z *effTable) string { return z.addHidden(key, "A", "", rounds) }
	ofB := func(z *effTable) string { return z.addHidden("spell:bless", "B", "B", held) }
	for name, row := range map[string]hiddenEnd{
		"Encerrar, a hidden effect":               {fixed, onA, pressEndOfEffect(playv1.EffectEndScope_EFFECT_END_SCOPE_THIS)},
		"Encerrar, a hidden caster's":             {hidden, ofB, pressEndOfEffect(playv1.EffectEndScope_EFFECT_END_SCOPE_THIS)},
		"Encerrar a hidden caster's whole effect": {hidden, ofB, pressEndOfEffect(playv1.EffectEndScope_EFFECT_END_SCOPE_CONCENTRATION_GROUP)},
		"Tirar de um alvo, a hidden effect": {fixed, onA, func(z *effTable, id string) {
			must(z.master.lasting.RemoveEffectTarget(z.t.Context(), rq(&playv1.RemoveEffectTargetRequest{
				CampaignId: z.campaign, EncounterId: z.enc.GetId(), IdempotencyKey: newKey(), EffectId: id, CombatantId: z.ids["A"],
			})))
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			touched, untouched := hiddenEndReads(t, row, true), hiddenEndReads(t, row, false)
			wantSameRemovalReads(t, "after the end and its undo", touched.unshown, untouched.unshown)
			for i, got := range touched.heard {
				if got != untouched.heard[i] {
					t.Errorf("player %d heard %q, want %q", i, got, untouched.heard[i])
				}
			}
		})
	}
}

// hiddenAreaReads is what each player reads and hears in a fight with a hidden caster who casts a Moonbeam out of their
// sight, which the master ends and takes back, or who casts nothing.
func hiddenAreaReads(t *testing.T, acts bool) (reads map[string]string, heard map[string][]string) {
	t.Helper()
	z := newZoneTableOf(t, &hiddenCaster{level: 5, spells: []string{"spell:moonbeam"}, fixedOrder: true})
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%v", r)
		}
	}()
	z.untilTurn(z.casterC)
	var zoneID string
	if acts {
		zones := z.cast(z.master, z.casterC, "spell:moonbeam", 2, awayCol, awayRow).GetEncounter().GetZones()
		if len(zones) != 1 {
			t.Fatalf("the master's cast holds the zones %v, want the beam", zones)
		}
		zoneID = zones[0].GetId()
	}
	watchers := z.streamsOf()
	if acts {
		prior := must(z.master.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()}))).GetUndoableEventId()
		z.endArea(z.enc.GetId(), zoneID)
		if got := must(z.master.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()}))).GetUndoableEventId(); got == "" || got == prior {
			t.Fatalf("after the press the master is offered %q (before it, %q), want the press", got, prior)
		}
		z.undoLast(z.enc.GetId())
	}
	reads = map[string]string{"the table screen": normalizeRead(screenRevision.ReplaceAllString(z.screenRead(), ""))}
	for name, p := range map[string]*person{"ana": z.ana, "caio": z.caio} {
		now := z.seenBy(p)
		text := jsonOf(now.e) + jsonOf(now.log) + string(now.states)
		reads[name] = normalizeRead(strings.ReplaceAll(text, z.foeName, "<foe>"))
	}
	events := z.endAndCollect(watchers)
	heard = map[string][]string{"ana": hintCases(events[z.ana]), "caio": hintCases(events[z.caio])}
	return reads, heard
}

func TestTheEndOfAHiddenCastersAreaAndItsUndoReadLikeNothingToThePlayers(t *testing.T) {
	t.Parallel()
	reads, heard := hiddenAreaReads(t, true)
	quiet, quietHeard := hiddenAreaReads(t, false)
	wantSameRemovalReads(t, "after the end of the area and its undo", reads, quiet)
	for who, want := range quietHeard {
		if !slices.Equal(heard[who], want) {
			t.Errorf("%s heard %v, want %v: what a table with no area hears", who, heard[who], want)
		}
	}
}
