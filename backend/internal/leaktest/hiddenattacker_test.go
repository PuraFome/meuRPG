package leaktest

import (
	"strings"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The attack of a creature the master hid proposes advantage because of the mark (RN-10, RN-34). The attacked player,
// another player and the table screen read the same whether the master rolled it as proposed or as if the creature were
// seen: in the reaction's window of a hit, in the log before and after the creature is shown, and while a roll is held,
// in every read and in what their streams send.

const hiddenWords = "que você escondeu"

// markNeedles are the mark's own words. "Outra fonte" alone may be a player's to read: an unseen enemy beside their
// shooter.
var markNeedles = []string{hiddenWords, "HIDDEN_BY_MASTER", "modeWithoutMark", "Outra fonte: vantagem"}

// alikeRead blanks what differs between two worlds by nature.
func alikeRead(s string) string { return revisions.ReplaceAllString(normalizeRead(s), `"$1":0`) }

// playersListen opens the streams of the two players and of the table screen; the returned function adds to the reads
// what the players' streams sent since, and checks that the screen's carried no content.
func (rt *rollsTable) playersListen(t *testing.T) func(map[string]string) map[string]string {
	t.Helper()
	w := rt.world
	toren, pens := w.watchStream(rt.caio), w.watchStream(rt.ana)
	tv := w.watchTV(w.master)
	w.settle(toren, pens)
	fromToren, fromPens := toren.count(), pens.count()
	return func(out map[string]string) map[string]string {
		t.Helper()
		w.settle(toren, pens)
		out[labelToren+" stream"] = alikeRead(strings.Join(eventsAfter(toren, fromToren), "\n"))
		out[labelPens+" stream"] = alikeRead(strings.Join(eventsAfter(pens, fromPens), "\n"))
		requireContentless(t, tv, markNeedles)
		return out
	}
}

// wantNothingOfTheMark compares the players' reads of the two worlds and looks in each for the mark's words.
func wantNothingOfTheMark(t *testing.T, when string, proposed, seen map[string]string) {
	t.Helper()
	for what, want := range seen {
		if proposed[what] != want {
			t.Errorf("%s: %s = %s\nrolled as if seen = %s", when, what, proposed[what], want)
		}
		for _, needle := range markNeedles {
			if strings.Contains(proposed[what], needle) {
				t.Errorf("%s: %s holds %q", when, what, needle)
			}
		}
	}
}

// hiddenHit is the reads around the hit of the hidden goblin on Toren, who has Shield, rolled with the dice and mode.
func hiddenHit(t *testing.T, faces []int32, mode playv1.RollMode) (waiting, rolled, shown map[string]string) {
	t.Helper()
	rt := newRollsTableWith(t, func(rt *rollsTable) {
		w, ctx := rt.world, rt.t.Context()
		sheet := w.toren.GetSheet()
		full := sheet.GetFull()
		full.Classes = append(full.Classes, &charactersv1.ClassLevel{ClassKey: "class:wizard", Level: 1})
		full.BaseScores.Intelligence = 14
		full.KnownSpellKeys, full.PreparedSpellKeys = []string{"spell:shield"}, []string{"spell:shield"}
		w.toren = must(w.master.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
			CampaignId: w.campaign, CharacterId: w.toren.GetId(), Revision: w.toren.GetRevision(), Name: w.toren.GetName(), Sheet: sheet,
		}))).GetCharacter()
	})
	w, m := rt.world, rt.master
	rt.toTurn("EscondidoA")
	heard := rt.playersListen(t)
	key := rt.optionsOf(m, "EscondidoA").GetAttackTargets()[0].GetAttackKey()
	hit := rt.mustAttack(m, "EscondidoA", key, labelToren, faces, func(r *playv1.RollAttackRequest) { r.RollMode = mode })
	// The positive control: the master reads the reason of the mark.
	if !strings.Contains(hit.String(), "HIDDEN_BY_MASTER") {
		t.Fatalf("the master's attack = %v, want the reason of the mark", hit)
	}
	e := rt.encounterOf(m)
	if len(e.GetReactionWindows()) != 1 || e.GetReactionWindows()[0].GetKind() != playv1.ReactionKind_REACTION_KIND_SHIELD {
		t.Fatalf("windows = %v, want Toren's Shield", e.GetReactionWindows())
	}
	waiting = heard(rt.playersRead(t, e.GetId()))
	answer := must(rt.caio.combat.AnswerReaction(t.Context(), rq(&playv1.AnswerReactionRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), WindowId: e.GetReactionWindows()[0].GetId(), Answer: playv1.ReactionChoice_REACTION_CHOICE_PASS, IdempotencyKey: newKey(),
	})))
	rolled = heard(rt.playersRead(t, e.GetId()))
	rolled[labelToren+" answer"] = alikeRead(jsonOf(answer))
	name := rt.combatantOf(m, "EscondidoA").GetLabel()
	must(m.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: rt.ids["EscondidoA"], IdempotencyKey: newKey(), Hidden: false,
	})))
	// The creature is shown: its name and its id are no secret from here on.
	for _, needle := range []string{name, rt.ids["EscondidoA"]} {
		w.secrets.allowNeedle(needle, rt.caio, rt.ana, w.tvReader())
	}
	return waiting, rolled, heard(rt.playersRead(t, e.GetId()))
}

func TestAHitOfAHiddenCreatureTellsNothingOfTheMark(t *testing.T) {
	waiting, rolled, shown := hiddenHit(t, []int32{10, 10}, playv1.RollMode_ROLL_MODE_UNSPECIFIED)
	seenWaiting, seenRolled, seenShown := hiddenHit(t, []int32{10}, playv1.RollMode_ROLL_MODE_NORMAL)
	wantNothingOfTheMark(t, "while Toren may react", waiting, seenWaiting)
	wantNothingOfTheMark(t, "after the hit", rolled, seenRolled)
	wantNothingOfTheMark(t, "after the creature is shown", shown, seenShown)
}

// heldHiddenRoll is what the players read while a hidden halfling's 1 waits for the master's Lucky answer.
func heldHiddenRoll(t *testing.T, faces []int32, mode playv1.RollMode) map[string]string {
	t.Helper()
	var npc string
	rt := newRollsTableWith(t, func(rt *rollsTable) {
		w, ctx := rt.world, rt.t.Context()
		npc = w.secrets.marker("hid-Sombra")
		created := must(w.master.characters.CreateCharacter(ctx, rq(&charactersv1.CreateCharacterRequest{
			CampaignId: w.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: npc,
			Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
				BaseScores: w.toren.GetSheet().GetFull().GetBaseScores(), RaceKey: "race:halfling",
				Classes: []*charactersv1.ClassLevel{{ClassKey: "class:fighter", Level: 2}}, WeaponKeys: []string{dagger},
			}}},
		}))).GetCharacter()
		hidden := true
		rt.more = []*playv1.Participant{{CharacterId: created.GetId(), Hidden: &hidden}}
	})
	w, m := rt.world, rt.master
	rt.toTurn(npc)
	must(m.combat.MoveCombatant(t.Context(), rq(&playv1.MoveCombatantRequest{CampaignId: w.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[npc], IdempotencyKey: newKey(), Col: 4, Row: 4, Forced: true})))
	heard := rt.playersListen(t)
	held := rt.mustAttack(m, npc, dagger, labelToren, faces, func(r *playv1.RollAttackRequest) { r.RollMode = mode })
	if held.GetHeldRollOffer().GetLucky() == nil {
		t.Fatalf("the roll = %v, want the Lucky question", held)
	}
	return heard(rt.playersRead(t, rt.encounter.GetId()))
}

func TestAHeldRollOfAHiddenCreatureTellsNothingOfTheMark(t *testing.T) {
	proposed := heldHiddenRoll(t, []int32{1, 1}, playv1.RollMode_ROLL_MODE_UNSPECIFIED)
	wantNothingOfTheMark(t, "while the roll is held", proposed, heldHiddenRoll(t, []int32{1}, playv1.RollMode_ROLL_MODE_NORMAL))
}
