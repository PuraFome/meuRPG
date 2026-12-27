package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	campaignsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaigns/v1"
	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// The flag concentration_advantage in a combat: advantage on the Constitution save that keeps a concentration after damage,
// and on no other save. Toren and Pensantus have the table feature, Brisa does not. Every name is invented.

const keptSentence = "Manter a concentração: vantagem"

// vigilSubclass makes a table subclass of the class that gives the flag, and returns its key.
func (a *armed) vigilSubclass(t *testing.T, class string) string {
	t.Helper()
	res, err := a.master.table.CreateTableEntry(t.Context(), connect.NewRequest(&rulesv1.CreateTableEntryRequest{
		CampaignId: a.campaignID,
		Body:       &rulesv1.CreateTableEntryRequest_TableSubclass{TableSubclass: flagSubclass(class, flagEffect(rules.FlagConcentrationAdvantage), "")},
	}))
	if err != nil {
		t.Fatalf("CreateTableEntry() error = %v", err)
	}
	return res.Msg.GetEntry().GetKey()
}

// newVigilParty is the party of the flag tests with Toren at level 9 (he has Indomitable) and Pensantus with a cantrip that
// asks a Constitution save.
func newVigilParty(t *testing.T) *armed {
	t.Helper()
	return newArmedWith(t, func(a *armed) {
		a.toren = a.caio.heroWith(t, a.campaignID, "Toren", classLevel("class:fighter", 9, a.vigilSubclass(t, "class:fighter")),
			abilities(16, 13, 14, 10, 10), []string{longsword}, nil, []string{"feature:fighter-fighting-style-defense"})
		a.pens = a.ana.heroWith(t, a.campaignID, "Pensantus", classLevel("class:wizard", 3, a.vigilSubclass(t, "class:wizard")),
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt, poisonSpray}, nil)
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, scores16(), []string{rapier}, nil)
	})
}

// vigilFight starts the close fight with the three of them concentrating.
func vigilFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newVigilParty(t)
	a.setRules(t, showSaveDC)
	e := a.closeFight(t)
	for _, who := range []string{"Toren", "Pensantus", "Brisa"} {
		a.concentrate(t, who, webSpell)
	}
	return a, e
}

// askedWindow has the master ask the save of who and returns the window as u reads it.
func (a *armed) askedWindow(t *testing.T, e *playv1.Encounter, u *user, who string, damage int32) *playv1.ReactionWindow {
	t.Helper()
	if _, err := a.askConcentration(t, a.master, e, who, damage, newKey()); err != nil {
		t.Fatalf("AskConcentrationSave() error = %v", err)
	}
	w := a.windowOf(t, u, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
	if w == nil {
		t.Fatalf("no save of %s waits", who)
	}
	return w
}

func typedTwoFaces(first, second int32) func(*playv1.ResolveConcentrationSaveRequest) {
	return func(r *playv1.ResolveConcentrationSaveRequest) {
		concentrationFace(first)(r)
		r.SecondD20Face = new(second)
	}
}

func wantPromptMode(t *testing.T, who string, w *playv1.ReactionWindow, mode string, sources ...string) {
	t.Helper()
	p := w.GetConcentrationSave()
	got := slices.Clone(p.GetModeSourcesPt())
	slices.Sort(got)
	slices.Sort(sources)
	if p.GetMode() != mode || !slices.Equal(got, sources) {
		t.Errorf("%s reads mode %q with %v, want %q with %v", who, p.GetMode(), got, mode, sources)
	}
}

func TestTheConcentrationSavePromptOfAFlagHolderAsksWithAdvantage(t *testing.T) {
	t.Parallel()
	a, e := vigilFight(t)
	w := a.askedWindow(t, e, a.ana, "Pensantus", 10)
	wantPromptMode(t, "Pensantus's player", w, "advantage", keptSentence)
	wantPromptMode(t, "the master", a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE), "advantage", keptSentence)
	if other := a.windowOf(t, a.caio, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE); other != nil {
		t.Errorf("another player reads the window %v", other)
	}
}

func TestTheConcentrationSavePromptWithoutTheFlagHasNoAdvantage(t *testing.T) {
	t.Parallel()
	a, e := vigilFight(t)
	wantPromptMode(t, "Brisa's player", a.askedWindow(t, e, a.bia, "Brisa", 10), "normal")
}

func TestTheConcentrationSaveOfAFlagHolderRollsTwoD20InTheApp(t *testing.T) {
	t.Parallel()
	a, e := vigilFight(t)
	w := a.askedWindow(t, e, a.ana, "Pensantus", 10)
	a.h.roller.queue(3, 18)
	res, err := a.resolveConcentration(t, a.ana, e, w.GetId(), func(r *playv1.ResolveConcentrationSaveRequest) {
		r.Roll = &playv1.ResolveConcentrationSaveRequest_RollInApp{RollInApp: true}
	})
	if err != nil {
		t.Fatalf("ResolveConcentrationSave() error = %v", err)
	}
	roll := res.GetResult().GetSave()
	if !slices.Equal(roll.GetFaces(), []int32{3, 18}) || roll.GetCountedIndex() != 1 || !res.GetResult().GetKept() {
		t.Errorf("the save = %v, want 3 and 18 with the 18 counted and kept", res.GetResult())
	}
	entries := a.reactionEntries(t, e)
	if !slices.ContainsFunc(entries, func(en *playv1.CombatLogEntry) bool { return strings.Contains(en.GetReactionTextPt(), "1d20 (18)") }) {
		t.Errorf("the lines = %v, want one that counts the 18", entries)
	}
}

func TestTheConcentrationSaveOfAFlagHolderTakesTwoTypedFaces(t *testing.T) {
	t.Parallel()
	a, e := vigilFight(t)
	w := a.askedWindow(t, e, a.ana, "Pensantus", 10)
	_, err := a.resolveConcentration(t, a.ana, e, w.GetId(), concentrationFace(18))
	wantCode(t, "one typed face", err, connect.CodeInvalidArgument)
	key := newKey()
	two := func(r *playv1.ResolveConcentrationSaveRequest) {
		typedTwoFaces(2, 18)(r)
		r.IdempotencyKey = key
	}
	res, err := a.resolveConcentration(t, a.ana, e, w.GetId(), two)
	if err != nil || !res.GetResult().GetKept() || res.GetResult().GetSave().GetCountedIndex() != 1 {
		t.Errorf("ResolveConcentrationSave(2, 18) = %v, %v; want the 18 to keep it", res.GetResult(), err)
	}
	again, err := a.resolveConcentration(t, a.ana, e, w.GetId(), two)
	if err != nil || !proto.Equal(again.GetResult(), res.GetResult()) {
		t.Errorf("the retry = %v, %v; want %v, the 18 still the one counted", again.GetResult(), err, res.GetResult())
	}
}

// The master's ask rolls the save of an NPC at once, with no window.
func TestTheConcentrationSaveOfAnNPCFlagHolderIsRolledAtOnceWithTwoD20(t *testing.T) {
	t.Parallel()
	a := newVigilParty(t)
	made, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_BOSS, Name: "Acolyte",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: scores16(), RaceKey: "race:human", Classes: []*charactersv1.ClassLevel{classLevel("class:druid", 3, a.vigilSubclass(t, "class:druid"))},
		}}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(Acolyte) error = %v", err)
	}
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: made.Msg.GetCharacter().GetId(), Hidden: new(false)}},
		npcRolls: []int{3},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		at:       map[string][2]int32{"Toren": {3, 3}, "Acolyte": {4, 3}, "Pensantus": {10, 3}, "Brisa": {4, 4}},
	})
	a.concentrate(t, "Acolyte", webSpell)
	a.h.roller.queue(3, 18)
	if _, err := a.askConcentration(t, a.master, e, "Acolyte", 10, newKey()); err != nil {
		t.Fatalf("AskConcentrationSave() error = %v", err)
	}
	if got := a.concentratingOn(t, "Acolyte"); got != webSpell {
		t.Errorf("the Acolyte concentrates on %q after 3 and 18, want %q", got, webSpell)
	}
	entries := a.reactionEntries(t, e)
	if !slices.ContainsFunc(entries, func(en *playv1.CombatLogEntry) bool { return strings.Contains(en.GetReactionTextPt(), "1d20 (18)") }) {
		t.Errorf("the lines = %v, want one that counts the 18", entries)
	}
}

func TestADisadvantageCancelsTheConcentrationAdvantage(t *testing.T) {
	t.Parallel()
	a, e := vigilFight(t)
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE combatants SET exhaustion_level = 3 WHERE id = $1`, a.id(t, "Pensantus")); err != nil {
		t.Fatalf("exhaust Pensantus: %v", err)
	}
	w := a.askedWindow(t, e, a.ana, "Pensantus", 10)
	wantPromptMode(t, "Pensantus's player", w, "normal", keptSentence, "Exaustão: desvantagem em testes de resistência")
	res, err := a.resolveConcentration(t, a.ana, e, w.GetId(), concentrationFace(18))
	if err != nil || len(res.GetResult().GetSave().GetFaces()) != 1 {
		t.Errorf("ResolveConcentrationSave(18) = %v, %v; want one d20", res.GetResult(), err)
	}
}

// Indomitable holds the failed save: the new roll takes the advantage too, and the same answer again says the same.
func TestAHeldConcentrationSaveOfAFlagHolderIsRolledAgainWithAdvantage(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		physical bool
		first    func(*playv1.ResolveConcentrationSaveRequest)
		again    func(*playv1.AnswerHeldRollRequest)
	}{
		"in the app": {false, func(r *playv1.ResolveConcentrationSaveRequest) {
			r.Roll = &playv1.ResolveConcentrationSaveRequest_RollInApp{RollInApp: true}
		}, indomitableAnswer(true, 0)},
		"real dice": {true, typedTwoFaces(2, 3), typedFacesAnswer(1, 15)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := vigilFight(t)
			if tc.physical {
				a.forceDice(t, campaignsv1.DiceMode_DICE_MODE_PHYSICAL)
			} else {
				a.h.roller.queue(2, 3, 1, 15)
			}
			w := a.askedWindow(t, e, a.caio, "Toren", 30)
			res, err := a.resolveConcentration(t, a.caio, e, w.GetId(), tc.first)
			hold := res.GetHeldRollOffer().GetHoldId()
			if err != nil || hold == "" {
				t.Fatalf("ResolveConcentrationSave() = %v, %v; want Indomitable's question", res, err)
			}
			a.wantKeptOnTheSecondFace(t, hold, tc.again)
		})
	}
}

// wantKeptOnTheSecondFace answers Toren's held save twice under one key with faces 1 and 15, and checks the 15 keeps it.
func (a *armed) wantKeptOnTheSecondFace(t *testing.T, hold string, answer func(*playv1.AnswerHeldRollRequest)) {
	t.Helper()
	key := newKey()
	for _, try := range []string{"the first answer", "the same answer again"} {
		out, err := a.answerHeldRollKey(t, a.caio, hold, key, answer)
		r := out.GetConcentrationSave().GetResult()
		if err != nil || !r.GetKept() || !slices.Equal(r.GetSave().GetFaces(), []int32{1, 15}) || r.GetSave().GetCountedIndex() != 1 {
			t.Errorf("%s = %v, %v; want 1 and 15 with the 15 keeping it", try, r, err)
		}
	}
}

// Poison Spray asks a Constitution save that keeps no concentration: the flag gives it nothing.
func TestAnotherConstitutionSaveOfAFlagHolderHasNoAdvantage(t *testing.T) {
	t.Parallel()
	a := newVigilParty(t)
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{3},
		players:  map[string]int32{"Pensantus": 20, "Toren": 10, "Brisa": 1},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {3, 4}, "Brisa": {4, 4}},
	})
	a.h.roller.queue(10)
	res := a.mustCast(t, a.master, e, "Pensantus", poisonSpray, nil, a.at(t, "Toren"), noCastRoll)
	save := res.GetCast().GetTargets()[0].GetSave()
	if len(save.GetRoll().GetFaces()) != 1 || hasSaveSource(save.GetSources()) {
		t.Errorf("Toren's save = %v, want one d20 and no concentration source", save)
	}
}

func hasSaveSource(sources []*playv1.AdvantageSource) bool {
	return slices.ContainsFunc(sources, func(s *playv1.AdvantageSource) bool {
		return s.GetKind() == playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_CONCENTRATION_KEPT
	})
}

// The facts of a combatant carry the flag, and only the sources of the save that keeps a concentration read it.
func TestOnlyTheConcentrationSourcesReadTheFlag(t *testing.T) {
	t.Parallel()
	facts := creatureFacts(playdb.Combatant{ID: "vigil"}, nil, link.Traits{Flags: []string{rules.FlagConcentrationAdvantage}})
	if got := concentrationSources(facts); combat.Resolve(got) != combat.ModeAdvantage {
		t.Errorf("the save that keeps a concentration has %v, want advantage", got)
	}
	if got := combat.SaveMode(combat.SaveScene{Creature: facts, Ability: "con", EffectVisible: true}); combat.Resolve(got) != combat.ModeNormal {
		t.Errorf("another Constitution save has %v, want none", got)
	}
}
