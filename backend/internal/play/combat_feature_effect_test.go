package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The lasting effect a feature of the table offers on a hit (#869). The features are invented.

const (
	featureApply  = playv1.HitRiderChoice_HIT_RIDER_CHOICE_APPLY
	proneCond     = "condition:prone"
	gelatinousKey = "monster:gelatinous-cube" // immune to prone
	ogreKey       = "monster:ogre"
)

// proneOnHit is a hit_rider that leaves the Prone condition until the end of the holder's next turn, public so that
// every player reads the chip.
func proneOnHit(freq string, edit ...func(*rulesv1.TableEffect)) *rulesv1.TableEffect {
	e := &rulesv1.TableEffect{
		Type: "hit_rider", Frequency: freq, Lasts: rules.HitLastsEndOfHolderTurn,
		HitEffect: &rulesv1.TableSpellEffect{
			Conditions: []string{proneCond}, Visibility: rulesv1.TableEffectAudience_TABLE_EFFECT_AUDIENCE_PUBLIC,
		},
	}
	for _, f := range edit {
		f(e)
	}
	return e
}

func riderSave(e *rulesv1.TableEffect) { e.SaveAbility, e.Ability = "str", "str" }

// poisons makes the effect one that gives no advantage against its target, for a second attack with one d20.
func poisons(e *rulesv1.TableEffect) { e.HitEffect.Conditions = []string{"condition:poisoned"} }

// featureRows are the effects in force as "target label | key | group".
func (a *armed) featureRows(t *testing.T) []string {
	t.Helper()
	return a.rowsOf(t, `SELECT c.label, s.source_key, s.group_id::text FROM combatant_states s JOIN combatants c ON c.id = s.combatant_id
		WHERE s.kind = 'effect' AND s.source_kind = 'feature'`)
}

func (a *armed) conditionsNow(t *testing.T, label string) []string {
	t.Helper()
	return byLabel(t, a.get(t, a.master), label).GetConditions()
}

// ragnaAttacksAgain lets Ragna attack again in the same turn.
func (a *armed) ragnaAttacksAgain(t *testing.T) {
	t.Helper()
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE combatants SET attacks_made = 0, action_used = false WHERE id = $1`, a.id(t, "Ragna")); err != nil {
		t.Fatalf("give the attacks back: %v", err)
	}
}

func lastingFight(t *testing.T, effects ...*rulesv1.TableEffect) (*armed, *playv1.Encounter) {
	t.Helper()
	a := sturdyFight(t, effects...)
	e := a.start(t, sturdyPlan(a, 4))
	return a, e
}

// effectMonsterFight is lastingFight with a monster of the key, "Alvo", beside Ragna.
func effectMonsterFight(t *testing.T, key string, effects ...*rulesv1.TableEffect) (*armed, *playv1.Encounter) {
	t.Helper()
	a := sturdyFight(t, effects...)
	p := sturdyPlan(a, 8)
	p.setup, p.at = true, nil
	e := a.start(t, p)
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Name, r.Hidden = key, 1, "Alvo", new(false)
	})
	a.begin(t, a.get(t, a.master))
	a.put(t, "Ragna", 3, 3)
	a.put(t, "Alvo", 4, 3)
	a.put(t, "Goblin", 3, 8)
	e = a.get(t, a.master)
	return a, e
}

func (a *armed) effectEntries(t *testing.T) int {
	t.Helper()
	n := 0
	for _, r := range a.log(t, a.master, a.get(t, a.master)).GetRounds() {
		for _, en := range r.GetEntries() {
			if en.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_EFFECT {
				n++
			}
		}
	}
	return n
}

// The offer says what the effect does, and APPLY puts it: one line, the rider's, and no line of an added effect.
func TestAFeaturesLastingEffect(t *testing.T) {
	t.Parallel()
	a, e := lastingFight(t, proneOnHit(rules.ExtraDamageEachHit))
	content, err := rules.LoadSRD()
	if err != nil {
		t.Fatalf("rules.LoadSRD() error = %v", err)
	}
	prone := content.NamePT(proneCond)
	a.hitFoe(t, e, "Goblin")
	o := a.oneFeatureOffer(t, a.caio)
	if o.GetChoice() != featureApply || o.GetMaxFt() != 0 || o.GetEffectTextPt() != "Goblin fica "+prone+" até o fim do seu próximo turno." {
		t.Errorf("Caio reads %v", o)
	}
	if got := a.oneFeatureOffer(t, a.master).GetEffectTextPt(); got != "Goblin fica "+prone+" até o fim do próximo turno de Ragna." {
		t.Errorf("the master reads %q", got)
	}
	a.answerFeature(t, e, featureApply, nil)
	if got := a.conditionsNow(t, "Goblin"); !slices.Contains(got, proneCond) {
		t.Errorf("Goblin's conditions = %v, want prone", got)
	}
	if line := a.lastRiderLine(t); line.GetChoice() != featureApply || line.GetResult() != playv1.HitRiderLogResult_HIT_RIDER_LOG_RESULT_APPLIED || line.GetSourceNamePt() == "" || line.GetNoEffectPt() != "" {
		t.Errorf("the master's line = %v", line)
	}
	if n := a.effectEntries(t); n != 0 {
		t.Errorf("%d effect lines, want none: the rider's line is the act's", n)
	}
	if got := a.featureRows(t); len(got) != 1 {
		t.Errorf("effects = %v, want one", got)
	}
}

func TestAFeaturesEffectRefusesAMoveAndADistance(t *testing.T) {
	t.Parallel()
	a, e := lastingFight(t, proneOnHit(rules.ExtraDamageEachHit), moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageEachHit))
	a.hitFoe(t, e, "Goblin")
	ft := int32(5)
	for _, o := range a.featureOffers(t, a.caio) {
		choices := map[string]struct {
			choice playv1.HitRiderChoice
			ft     *int32
		}{"apply on a push": {featureApply, nil}}
		if o.GetChoice() == featureApply {
			choices = map[string]struct {
				choice playv1.HitRiderChoice
				ft     *int32
			}{"push": {featurePush, nil}, "pull": {playv1.HitRiderChoice_HIT_RIDER_CHOICE_PULL, nil}, "distance": {featureApply, &ft}}
		}
		for name, tc := range choices {
			_, err := a.useFeature(t, a.caio, e, o.GetId(), tc.choice, tc.ft)
			if connect.CodeOf(err) != connect.CodeInvalidArgument {
				t.Errorf("%s: error = %v, want invalid_argument", name, err)
			}
		}
	}
}

// A second answer of the same rider replaces the row, and its undo brings the first back.
func TestASecondAnswerReplacesTheEffectAndItsUndoBringsItBack(t *testing.T) {
	t.Parallel()
	a, e := lastingFight(t, proneOnHit(rules.ExtraDamageEachHit, poisons))
	a.hitFoe(t, e, "Goblin")
	a.answerFeature(t, e, featureApply, nil)
	first := a.featureRows(t)
	a.ragnaAttacksAgain(t)
	a.hitFoe(t, e, "Goblin")
	w := newUndoWatch(t, a)
	w.run(t, "the second answer", nil, func() { a.answerFeature(t, e, featureApply, nil) })
	a.answerFeature(t, e, featureApply, nil)
	if got := a.featureRows(t); len(got) != 1 || slices.Equal(got, first) {
		t.Errorf("effects = %v, want one new row in place of %v", got, first)
	}
	a.mustUndo(t, e)
	if got := a.featureRows(t); !slices.Equal(got, first) {
		t.Errorf("effects = %v, want %v back", got, first)
	}
}

func TestTheEffectsOfTwoFeaturesBothHold(t *testing.T) {
	t.Parallel()
	a, e := lastingFight(t, proneOnHit(rules.ExtraDamageEachHit), proneOnHit(rules.ExtraDamageEachHit, func(x *rulesv1.TableEffect) {
		x.HitEffect = &rulesv1.TableSpellEffect{Modifiers: []*rulesv1.TableEffectModifier{{
			Kind: rulesv1.TableEffectModifierKind_TABLE_EFFECT_MODIFIER_KIND_ATTACK_DISADVANTAGE, ExceptSource: true,
		}}}
		x.Lasts = rules.HitLastsStartOfHolderTurn
	}))
	a.hitFoe(t, e, "Goblin")
	offers := a.featureOffers(t, a.caio)
	if len(offers) != 2 || offers[0].GetHitId() != offers[1].GetHitId() {
		t.Fatalf("offers = %v, want two of one hit", offers)
	}
	texts := []string{offers[0].GetEffectTextPt(), offers[1].GetEffectTextPt()}
	if want := "Até o começo do seu próximo turno, Goblin tem desvantagem para atacar quem não for você."; !slices.Contains(texts, want) {
		t.Errorf("texts = %q, want one %q", texts, want)
	}
	a.answerFeature(t, e, featureApply, nil)
	a.answerFeature(t, e, featureApply, nil)
	if got := a.featureRows(t); len(got) != 2 {
		t.Errorf("effects = %v, want two", got)
	}
	// except_source reads the row's source: the attacker.
	got := a.rowsOf(t, `SELECT DISTINCT source_id::text FROM combatant_states WHERE kind = 'effect' AND source_kind = 'feature'`)
	if !slices.Equal(got, []string{a.id(t, "Ragna")}) {
		t.Errorf("sources = %v, want Ragna alone", got)
	}
}

func TestAOnceATurnEffectClosesItsOwnOffers(t *testing.T) {
	t.Parallel()
	a, e := lastingFight(t, proneOnHit(rules.ExtraDamageOncePerTurn, poisons), moveEffect(rules.ForcedMovePush, 5, rules.ExtraDamageEachHit))
	a.hitFoe(t, e, "Goblin")
	a.ragnaAttacksAgain(t)
	a.hitFoe(t, e, "Goblin")
	applies := func() (ids []string) {
		for _, o := range a.featureOffers(t, a.caio) {
			if o.GetChoice() == featureApply {
				ids = append(ids, o.GetId())
			}
		}
		return ids
	}
	if len(applies()) != 2 {
		t.Fatalf("offers = %v, want two APPLY", applies())
	}
	if _, err := a.useFeature(t, a.caio, e, applies()[0], featureApply, nil); err != nil {
		t.Fatalf("UseHitRider() error = %v", err)
	}
	if got := applies(); len(got) != 0 {
		t.Errorf("APPLY offers = %v, want the other closed", got)
	}
	if got := len(a.featureOffers(t, a.caio)); got != 2 {
		t.Errorf("%d offers left, want the two pushes", got)
	}
	a.ragnaAttacksAgain(t)
	a.hitFoe(t, e, "Goblin")
	if got := applies(); len(got) != 0 {
		t.Errorf("APPLY offers = %v, want none: the turn's use is spent", got)
	}
}

func TestAFeaturesEffectSave(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		d20    int
		result playv1.HitRiderLogResult
		prone  bool
	}{
		"failed": {1, playv1.HitRiderLogResult_HIT_RIDER_LOG_RESULT_FAILED, true},
		"passed": {20, playv1.HitRiderLogResult_HIT_RIDER_LOG_RESULT_SAVED, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := lastingFight(t, proneOnHit(rules.ExtraDamageEachHit, riderSave))
			a.hitFoe(t, e, "Goblin")
			a.h.roller.queue(tc.d20)
			a.answerFeature(t, e, featureApply, nil)
			if got := slices.Contains(a.conditionsNow(t, "Goblin"), proneCond); got != tc.prone {
				t.Errorf("Goblin prone = %v, want %v", got, tc.prone)
			}
			if line := a.lastRiderLine(t); line.GetResult() != tc.result || !line.GetNumbers() {
				t.Errorf("the master's line = %v", line)
			}
		})
	}
}

// An immune target with a save reads as one that passed.
func TestAnImmuneTargetOfASavedEffectReadsAsPassed(t *testing.T) {
	t.Parallel()
	a, e := effectMonsterFight(t, gelatinousKey, proneOnHit(rules.ExtraDamageEachHit, riderSave))
	a.hitFoe(t, e, "Alvo")
	a.h.roller.queue(1)
	a.answerFeature(t, e, featureApply, nil)
	if line := a.lastRiderLine(t); line.GetResult() != playv1.HitRiderLogResult_HIT_RIDER_LOG_RESULT_SAVED {
		t.Errorf("the master's line = %v, want a save passed", line)
	}
	if got := a.featureRows(t); len(got) != 0 {
		t.Errorf("effects = %v, want none", got)
	}
}

// immuneRead is what one player reads of an answer: the offer's sentence, the line, and the chips and conditions of the
// target.
type immuneRead struct {
	text                      string
	line                      *playv1.CombatLogHitRider
	labels, conditions, names []string
}

// readImmunity has the effect answered on a monster of the key, and returns what Caio and Ana read of it.
func readImmunity(t *testing.T, key string, immune bool) (reads []immuneRead) {
	t.Helper()
	a, e := effectMonsterFight(t, key, proneOnHit(rules.ExtraDamageEachHit))
	a.hitFoe(t, e, "Alvo")
	text := a.oneFeatureOffer(t, a.caio).GetEffectTextPt()
	a.answerFeature(t, e, featureApply, nil)
	for _, u := range []*user{a.caio, a.ana} {
		target := byLabel(t, a.get(t, u), "Alvo")
		var labels []string
		for _, l := range target.GetEffectLabels() {
			labels = append(labels, l.GetTextPt())
		}
		reads = append(reads, immuneRead{
			text: text, line: a.lastRiderLineOf(t, u), labels: labels, conditions: target.GetConditions(), names: target.GetConditionNamesPt(),
		})
	}
	if got := slices.Contains(a.conditionsNow(t, "Alvo"), proneCond); got == immune {
		t.Errorf("immune %v: Alvo prone = %v", immune, got)
	}
	if got := a.lastRiderLine(t).GetNoEffectPt(); (got != "") != immune {
		t.Errorf("immune %v: the master's reason = %q", immune, got)
	}
	return reads
}

// Without a save the effect goes on an immune target and gives nothing: the players read what they read of any other
// target, and the master alone why.
func TestAnImmuneTargetReadsAsAnyOther(t *testing.T) {
	t.Parallel()
	immune := readImmunity(t, gelatinousKey, true)
	other := readImmunity(t, ogreKey, false)
	for i := range immune {
		x, y := immune[i], other[i]
		if x.text != y.text || !proto.Equal(x.line, y.line) || !slices.Equal(x.labels, y.labels) || !slices.Equal(x.conditions, y.conditions) || !slices.Equal(x.names, y.names) {
			t.Errorf("player %d reads %+v of the immune target and %+v of the other", i, x, y)
		}
		if len(x.labels) == 0 || !slices.Contains(x.conditions, proneCond) {
			t.Errorf("player %d reads no chip or no condition: the positive control", i)
		}
	}
}

// The effect ends at the holder's NEXT turn, never at the one in progress.
func TestWhenAFeaturesEffectEnds(t *testing.T) {
	t.Parallel()
	type at struct {
		who   string
		round int32
		held  bool
	}
	for name, tc := range map[string]struct {
		edit  func(*rulesv1.TableEffect)
		steps []at
	}{
		"start of the next turn": {
			edit:  func(e *rulesv1.TableEffect) { e.Lasts = rules.HitLastsStartOfHolderTurn },
			steps: []at{{"Goblin", 1, true}, {"Ragna", 2, false}},
		},
		"end of the next turn": {
			edit:  func(*rulesv1.TableEffect) {},
			steps: []at{{"Goblin", 1, true}, {"Ragna", 2, true}, {"Pensantus", 2, false}},
		},
		"two rounds": {
			edit:  func(e *rulesv1.TableEffect) { e.Lasts, e.DurationRounds = "", "2" },
			steps: []at{{"Ragna", 2, true}, {"Ragna", 3, false}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := lastingFight(t, proneOnHit(rules.ExtraDamageEachHit, tc.edit))
			a.hitFoe(t, e, "Goblin")
			a.answerFeature(t, e, featureApply, nil)
			for _, s := range tc.steps {
				a.endTurnsUntil(t, s.who, s.round)
				if got := len(a.featureRows(t)) == 1; got != s.held {
					t.Errorf("at %s's turn of round %d: held = %v, want %v", s.who, s.round, got, s.held)
				}
			}
		})
	}
}

// undoEffectFight is the fight of a case of the undo: the once-a-turn effect, with a save or a monster of the key.
func undoEffectFight(t *testing.T, save bool, key string) (*armed, *playv1.Encounter, string) {
	t.Helper()
	effect := proneOnHit(rules.ExtraDamageOncePerTurn)
	if save {
		riderSave(effect)
	}
	if key != "" {
		a, e := effectMonsterFight(t, key, effect)
		return a, e, "Alvo"
	}
	a, e := lastingFight(t, effect)
	return a, e, "Goblin"
}

// The undo of an answer deletes the row, opens the offer again and gives the turn's use back.
func TestUndoOfAFeaturesEffect(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		choice playv1.HitRiderChoice
		save   bool
		faces  []int
		key    string
	}{
		"applied":     {choice: featureApply},
		"refused":     {choice: featureDecline},
		"failed save": {choice: featureApply, save: true, faces: []int{1}},
		"passed save": {choice: featureApply, save: true, faces: []int{20}},
		"immune":      {choice: featureApply, key: gelatinousKey},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, target := undoEffectFight(t, tc.save, tc.key)
			w := newUndoWatch(t, a)
			a.hitFoe(t, e, target)
			id := a.oneFeatureOffer(t, a.caio).GetId()
			w.run(t, "the answer", nil, func() {
				a.h.roller.queue(tc.faces...)
				if _, err := a.useFeature(t, a.caio, e, id, tc.choice, nil); err != nil {
					t.Fatalf("UseHitRider() error = %v", err)
				}
			})
			if got := a.featureRows(t); len(got) != 0 {
				t.Errorf("effects = %v, want none", got)
			}
			if got := a.oneFeatureOffer(t, a.caio).GetId(); got != id {
				t.Errorf("offer = %s, want %s open again", got, id)
			}
			a.mustUndo(t, e) // the hit's damage
			if got := a.featureOffers(t, a.master); len(got) != 0 {
				t.Errorf("offers after the hit's undo = %v, want none", got)
			}
		})
	}
}
