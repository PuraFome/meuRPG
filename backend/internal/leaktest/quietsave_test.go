package leaktest

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// The saving throw of an effect the master hides (RN-10, RN-22): its roller's player reads the
// ability and "Outra fonte", and nothing of what a pass or a failure does, so two effects that ask
// the same ability read the same. The master reads all of it, and the effect left in the open is
// the control.

const (
	quietLabel = "Zorvak4321"
	// quietHighDC is a DC no d20 reaches and no other number of an answer matches; quietLowDC is one a 15 passes.
	quietHighDC = 37
	quietLowDC  = 3
)

// quietEffects are two Wisdom saves of the catalog, with different names, texts and conditions.
var quietEffects = []string{"spell:hold-person", "spell:hideous-laughter"}

// quietWords are the words of the effects that only who may read them gets.
var quietWords = []string{"Imobilizar", "Riso", "spell:hold-person", "spell:hideous-laughter", quietLabel, "acabou", "Se passar", "Astúcia"}

// quietScene is how a save is set: the effect, its DC, the race of Toren, and what the players see.
type quietScene struct {
	key, race string
	dc        int32
	visible   bool
	showDC    bool
}

// quietFight puts the effect on Toren on his turn and ends it, which asks him to save: it returns
// the world and the window.
func quietFight(t *testing.T, s quietScene) (*world, string) {
	t.Helper()
	w := newWorld(t)
	mage := w.reactionFight()
	w.torenOfRace(s.race)
	if s.showDC {
		w.showSaveDC(true)
	}
	w.quietEffect(mage, s)
	toren := w.combatant(w.toren)
	must(w.master.combat.EndTurn(t.Context(), rq(&playv1.EndTurnRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), IdempotencyKey: newKey(), ExpectedCombatantId: toren.GetId(), DiscardPendingDamage: true,
	})))
	win := windowOfKind(w.caio, w, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if win == nil {
		t.Fatal("Toren's save is not asked")
	}
	return w, win.GetId()
}

// torenOfRace gives Toren's sheet the race.
func (w *world) torenOfRace(race string) {
	w.t.Helper()
	ctx := w.t.Context()
	now := must(w.master.characters.GetCharacter(ctx, rq(&charactersv1.GetCharacterRequest{CampaignId: w.campaign, CharacterId: w.toren.GetId()}))).GetCharacter()
	must(w.master.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
		CampaignId: w.campaign, CharacterId: now.GetId(), Revision: now.GetRevision(), Name: now.GetName(), Sheet: w.fullSheet("class:wizard", race, 1),
	})))
}

func (w *world) quietEffect(caster *playv1.Combatant, s quietScene) {
	w.t.Helper()
	toren := w.combatant(w.toren)
	must(w.master.lasting.AddLastingEffect(w.t.Context(), rq(&playv1.AddLastingEffectRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), IdempotencyKey: newKey(), CatalogKey: s.key,
		TargetIds: []string{toren.GetId()}, CasterId: caster.GetId(), SaveDc: new(s.dc), PlayerVisible: &s.visible, PlayerLabel: quietLabel,
		Duration: &playv1.EffectDurationChoice{Kind: playv1.EffectDurationKind_EFFECT_DURATION_KIND_ROUNDS, Rounds: 10, AnchorCombatantId: toren.GetId()},
	})))
}

// quietRoll is a RollEffectSave with a typed d20; two says to type it twice, for a roll with advantage.
func (w *world) quietRoll(p *person, window, key string, face int32, two bool) reply {
	w.t.Helper()
	req := &playv1.RollEffectSaveRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), WindowId: window, IdempotencyKey: key,
		Roll: &playv1.RollEffectSaveRequest_D20Face{D20Face: face},
	}
	if two {
		req.SecondD20Face = &face
	}
	return w.ok(p.name+" RollEffectSave", p.call(playv1connect.LastingEffectServiceRollEffectSaveProcedure, req))
}

// tvAnswer is the answer of the table screen, which the master's tab asks.
func (w *world) tvAnswer() reply {
	w.t.Helper()
	return w.ok("GetTableScreen", w.master.call(playv1connect.TableScreenServiceGetTableScreenProcedure, &playv1.GetTableScreenRequest{CampaignId: w.campaign}))
}

var (
	quietTime = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z`)
	quietWait = regexp.MustCompile(`"waitedMs":\s*"\d+",?`)
)

// settled is the message with what two worlds differ in by nature fixed: the ids, named by the order they
// first appear in, the timestamps and how long a wait has run. Of the reader's own combatant only the id
// and the label stay: the conditions an effect gives a character are its player's to read.
func settled(t *testing.T, msg proto.Message) proto.Message {
	t.Helper()
	cp := proto.Clone(msg)
	var enc *playv1.Encounter
	switch m := cp.(type) {
	case *playv1.GetEncounterResponse:
		enc = m.GetEncounter()
	case *playv1.RollEffectSaveResponse:
		enc = m.GetEncounter()
	}
	for i, c := range enc.GetCombatants() {
		if c.GetMine() {
			enc.Combatants[i] = &playv1.Combatant{Id: c.GetId(), Label: c.GetLabel()}
		}
	}
	body, err := protojson.Marshal(cp)
	if err != nil {
		t.Fatal(err)
	}
	text := quietTime.ReplaceAllString(quietWait.ReplaceAllString(string(body), ""), "2000-01-01T00:00:00Z")
	seen := map[string]int{}
	text = readID.ReplaceAllStringFunc(text, func(id string) string {
		if _, ok := seen[id]; !ok {
			seen[id] = len(seen) + 1
		}
		return "id" + strconv.Itoa(seen[id])
	})
	// A comma left before a closing brace by the removed wait.
	text = regexp.MustCompile(`,\s*}`).ReplaceAllString(text, "}")
	out := cp.ProtoReflect().New().Interface()
	if err := protojson.Unmarshal([]byte(text), out); err != nil {
		t.Fatalf("read the settled message: %v", err)
	}
	return out
}

// quietPart is one thing somebody who may not read the effect is told.
type quietPart struct {
	name string
	msg  proto.Message
}

// quietTaker gathers what the players and the TV are told of a save.
type quietTaker struct {
	t     *testing.T
	w     *world
	parts []quietPart
}

// read takes what each player and the TV read now, and inspects the players' answers for canaries.
func (q *quietTaker) read(when string) {
	q.t.Helper()
	for _, p := range []*person{q.w.ana, q.w.caio} {
		for i, r := range q.w.reads(p) {
			q.inspect(p, p.name+" "+when+" "+strconv.Itoa(i), r)
		}
	}
	q.inspect(q.w.tvReader(), "the table screen "+when, q.w.tvAnswer())
}

func (q *quietTaker) inspect(p *person, name string, r reply) {
	q.t.Helper()
	for _, f := range q.w.inspect(p, r, nil) {
		q.t.Errorf("%s: %s", name, f)
	}
	q.parts = append(q.parts, quietPart{name, r.msg})
}

// answer has Caio roll the save and retry the call, which reads the same: the dice and saved alone.
func (q *quietTaker) answer(window string, saved bool, face int32) {
	q.t.Helper()
	key := newKey()
	var results []*playv1.EffectSaveResult
	for _, name := range []string{"the answer", "the retried answer"} {
		r := q.w.quietRoll(q.w.caio, window, key, face, true) // the gnome has advantage
		q.inspect(q.w.caio, name, r)
		res := r.msg.(*playv1.RollEffectSaveResponse).GetResult()
		if res.Dc != nil || res.GetEffectEnded() || res.GetTextPt() != "" || res.GetSaved() != saved || res.GetD20() != face {
			q.t.Errorf("%s = %v, want the dice and saved = %v, with no DC, end nor text", name, res, saved)
		}
		results = append(results, res)
	}
	if !proto.Equal(results[0], results[1]) {
		q.t.Errorf("the first answer and the retried one differ:\n%v\n%v", results[0], results[1])
	}
}

// quietParts is everything the players and the TV are told of a save: the question, the answer, the
// retried answer and what they read after it, with the live hints.
func quietParts(t *testing.T, s quietScene, face int32) (parts []quietPart, hints map[string]string) {
	t.Helper()
	w, window := quietFight(t, s)
	q := &quietTaker{t: t, w: w}
	w.secrets.add(&canary{needle: quietLabel, kind: "effect-label"})
	if s.dc == quietHighDC {
		w.secrets.number("quiet-save-dc", quietHighDC, "dc")
	}
	got := w.hiddenOnlyEvents(func() {
		q.read("asked")
		q.answer(window, s.dc == quietLowDC, face)
		q.read("answered")
	})
	for _, p := range q.parts {
		wantNoQuietWord(t, p)
		parts = append(parts, quietPart{p.name, settled(t, p.msg)})
	}
	hints = map[string]string{}
	for _, p := range []*person{w.ana, w.caio} {
		hints[p.name] = normalizeRead(strings.Join(got[p.name], "\n"))
	}
	return parts, hints
}

func wantNoQuietWord(t *testing.T, p quietPart) {
	t.Helper()
	body, err := protojson.Marshal(p.msg)
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range quietWords {
		if strings.Contains(string(body), word) {
			t.Errorf("%s holds %q", p.name, word)
		}
	}
}

func TestRN10_ASaveOfAHiddenEffectReadsTheSameWhateverTheEffectIs(t *testing.T) {
	for name, tc := range map[string]struct {
		dc, face int32
	}{"a pass": {quietLowDC, 15}, "a failure": {quietHighDC, 5}} {
		for _, showDC := range []bool{false, true} {
			t.Run(name+"/rule "+strconv.FormatBool(showDC), func(t *testing.T) {
				// A gnome: the advantage against magic is a reason of this roll.
				checkSameSaves(t, quietScene{race: "race:gnome", dc: tc.dc, showDC: showDC}, tc.face)
			})
		}
	}
}

func checkSameSaves(t *testing.T, s quietScene, face int32) {
	t.Helper()
	var runs [][]quietPart
	var hints []map[string]string
	for _, key := range quietEffects {
		s.key = key
		parts, h := quietParts(t, s, face)
		runs, hints = append(runs, parts), append(hints, h)
	}
	wantSameParts(t, runs[0], runs[1])
	for p, h := range hints[0] {
		if h != hints[1][p] {
			t.Errorf("%s's live hints differ:\n%s\n---\n%s", p, h, hints[1][p])
		}
	}
}

func wantSameParts(t *testing.T, a, b []quietPart) {
	t.Helper()
	if len(a) != len(b) {
		t.Fatalf("the two effects give %d and %d answers", len(a), len(b))
	}
	for _, x := range a {
		i := slices.IndexFunc(b, func(y quietPart) bool { return y.name == x.name })
		if i < 0 || !proto.Equal(x.msg, b[i].msg) {
			t.Errorf("%s differs between the two effects:\n%v\n---\n%v", x.name, x.msg, b[max(i, 0)].msg)
		}
	}
}

// What the question itself says, and the positive controls: the master reads the effect, its DC and
// what a pass does; the player of an effect in the open reads them as the table lets them.
func TestRN10_TheQuestionOfASaveFollowsWhoMayReadTheEffect(t *testing.T) {
	for _, visible := range []bool{false, true} {
		for _, showDC := range []bool{false, true} {
			t.Run("visible "+strconv.FormatBool(visible)+"/rule "+strconv.FormatBool(showDC), func(t *testing.T) {
				checkQuietQuestion(t, quietScene{key: "spell:hold-person", race: "race:gnome", dc: quietHighDC, visible: visible, showDC: showDC})
			})
		}
	}
}

func checkQuietQuestion(t *testing.T, s quietScene) {
	t.Helper()
	w, _ := quietFight(t, s)
	const kind = playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE
	master := windowOfKind(w.master, w, kind).GetEffectSave()
	wantNamedQuestion(t, "the master", master, quietHighDC)
	mine := windowOfKind(w.caio, w, kind).GetEffectSave()
	if mine.GetAbility() != "wis" || mine.GetMode() != "advantage" || len(mine.GetModeSourcesPt()) != 1 {
		t.Fatalf("Caio's question = %v, want a Wisdom save with advantage for one reason", mine)
	}
	if other := mine.GetModeSourcesPt()[0] == "Outra fonte: vantagem"; other == s.visible {
		t.Errorf("Caio's reason = %q, visible = %v", mine.GetModeSourcesPt(), s.visible)
	}
	if !s.visible {
		wantQuietQuestion(t, mine)
		return
	}
	var dc int32
	if s.showDC {
		dc = quietHighDC
	}
	wantNamedQuestion(t, "Caio", mine, dc)
}

// wantNamedQuestion checks a question of a Hold Person that says all of it; dc 0 is no DC.
func wantNamedQuestion(t *testing.T, who string, p *playv1.EffectSavePrompt, dc int32) {
	t.Helper()
	got := []string{p.GetSourceNamePt(), p.GetTextPt(), strconv.Itoa(int(p.GetDc())), p.GetPhase().String()}
	want := []string{
		"Imobilizar Pessoa", "Teste de resistência de Sabedoria. Se passar, o efeito acaba sobre você. Se falhar, ele continua.",
		strconv.Itoa(int(dc)), playv1.EffectPhase_EFFECT_PHASE_END.String(),
	}
	if !slices.Equal(got, want) || p.GetEffectId() == "" {
		t.Errorf("%s's question = %v, want %q", who, p, want)
	}
}

func wantQuietQuestion(t *testing.T, p *playv1.EffectSavePrompt) {
	t.Helper()
	got := []string{p.GetEffectId(), p.GetSourceNamePt(), p.GetTextPt(), p.GetPhase().String()}
	want := []string{"", "Outra fonte", "Teste de resistência de Sabedoria.", playv1.EffectPhase_EFFECT_PHASE_UNSPECIFIED.String()}
	if !slices.Equal(got, want) || p.Dc != nil {
		t.Errorf("Caio's question of a hidden effect = %v, want %q and no DC", p, want)
	}
}

func TestRN10_TheAnswerToASaveFollowsWhoRolledIt(t *testing.T) {
	for name, tc := range map[string]struct {
		visible, master bool
	}{"the master rolls a hidden one": {false, true}, "the player rolls one in the open": {true, false}} {
		for _, showDC := range []bool{false, true} {
			t.Run(name+"/rule "+strconv.FormatBool(showDC), func(t *testing.T) {
				w, window := quietFight(t, quietScene{key: "spell:hold-person", race: "race:human", dc: quietLowDC, visible: tc.visible, showDC: showDC})
				who := w.caio
				if tc.master {
					who = w.master
				}
				res := w.quietRoll(who, window, newKey(), 15, false).msg.(*playv1.RollEffectSaveResponse).GetResult()
				if !res.GetSaved() || !res.GetEffectEnded() || res.GetTextPt() != "Imobilizar Pessoa acabou." || (res.Dc != nil) != (tc.master || showDC) {
					t.Errorf("the answer = %v, want the effect ended and named", res)
				}
			})
		}
	}
}

// A held roll of the save: a halfling's 1 asks Lucky, and the answer that follows is read like any other.
func TestRN10_TheAnswerAfterAHeldRollOfAHiddenEffectsSaveSaysNoMore(t *testing.T) {
	for _, visible := range []bool{false, true} {
		t.Run("visible "+strconv.FormatBool(visible), func(t *testing.T) {
			w, window := quietFight(t, quietScene{key: "spell:hold-person", race: "race:halfling", dc: quietLowDC, visible: visible, showDC: true})
			asked := w.quietRoll(w.caio, window, newKey(), 1, false)
			hold := asked.msg.(*playv1.RollEffectSaveResponse).GetHeldRollOffer().GetHoldId()
			if hold == "" {
				t.Fatalf("the 1 asks no question: %s", asked.body)
			}
			req := &playv1.AnswerHeldRollRequest{CampaignId: w.campaign, HoldId: hold, IdempotencyKey: newKey(), Answer: &playv1.AnswerHeldRollRequest_Lucky{
				Lucky: &playv1.LuckyAnswer{Reroll: true, Roll: &playv1.LuckyAnswer_TypedFace{TypedFace: 15}},
			}}
			var answers []*playv1.EffectSaveResult
			for range 2 { // the answer, and its retry
				r := w.ok("AnswerHeldRoll", w.caio.call(playv1connect.ResourceServiceAnswerHeldRollProcedure, req))
				answers = append(answers, r.msg.(*playv1.AnswerHeldRollResponse).GetEffectSave().GetResult())
			}
			wantHeldAnswers(t, answers, visible)
		})
	}
}

// wantHeldAnswers checks the answer to a held roll of a save that passed, and its retry.
func wantHeldAnswers(t *testing.T, answers []*playv1.EffectSaveResult, visible bool) {
	t.Helper()
	for _, res := range answers {
		if !res.GetSaved() {
			t.Errorf("the answer = %v, want a pass", res)
		}
	}
	first := answers[0]
	if first.GetEffectEnded() != visible {
		t.Errorf("the answer = %v, want effect_ended = %v", first, visible)
	}
	if visible {
		if first.GetTextPt() != "Imobilizar Pessoa acabou." || first.Dc == nil {
			t.Errorf("the answer of an effect in the open = %v, want its text and DC", first)
		}
		return
	}
	if first.GetTextPt() != "" || first.Dc != nil || !proto.Equal(first, answers[1]) {
		t.Errorf("the answers of a hidden effect = %v and %v, want the same, with no text nor DC", first, answers[1])
	}
}

// The save that damage asks again has advantage because of what the effect is: hidden, the reason is
// another source.
func TestRN10_TheAdvantageAfterDamageOfAHiddenEffectIsAnotherSource(t *testing.T) {
	for _, visible := range []bool{false, true} {
		t.Run("visible "+strconv.FormatBool(visible), func(t *testing.T) {
			w := newWorld(t)
			toren, bandit := w.banditsTurn()
			w.quietEffect(bandit, quietScene{key: "spell:hideous-laughter", dc: quietHighDC, visible: visible})
			w.banditHitsToren(toren, bandit, 1)
			const kind = playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE
			win := windowOfKind(w.caio, w, kind)
			if win == nil {
				t.Fatal("the damage asks no save")
			}
			mine := win.GetEffectSave()
			other := slices.Equal(mine.GetModeSourcesPt(), []string{"Outra fonte: vantagem"})
			if mine.GetMode() != "advantage" || other == visible || len(mine.GetModeSourcesPt()) != 1 {
				t.Errorf("Caio's question = %v, want advantage with another source = %v", mine, !visible)
			}
			if r := w.openWindow(w.master, kind); !contains(r.body, "Riso") || contains(r.body, "Outra fonte") {
				t.Error("the master does not read the effect and its reason")
			}
		})
	}
}
