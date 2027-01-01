package leaktest

import (
	"testing"

	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The passive Perception of a character is the master's to read in the party, and its own player's: it changes
// nothing of what another player or the table screen reads (RN-20).

// passiveRead gives Ana's character the skill and reads what everyone is told, with the number the master reads for
// her character beside it. Then the master changes her vitals, and Caio's live session and stream are read too: the
// vitals, the passive number among them, travel in both.
func passiveRead(t *testing.T, skill string) (map[string]string, int32) {
	t.Helper()
	q := newQuietSaveTable(t, false)
	w, ctx := q.w, t.Context()
	var id string
	for _, c := range q.read().GetCombatants() {
		if c.GetId() == q.caster {
			id = c.GetCharacterId()
		}
	}
	ch := must(w.master.characters.GetCharacter(ctx, rq(&charactersv1.GetCharacterRequest{CampaignId: w.campaign, CharacterId: id}))).GetCharacter()
	sheet := ch.GetSheet()
	sheet.GetFull().SkillProficiencyKeys = append(sheet.GetFull().SkillProficiencyKeys, skill)
	must(w.master.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
		CampaignId: w.campaign, CharacterId: id, Revision: ch.GetRevision(), Name: ch.GetName(), Sheet: sheet,
	})))
	var passive int32
	for _, v := range must(w.master.play.GetLiveSession(ctx, rq(&playv1.GetLiveSessionRequest{CampaignId: w.campaign}))).GetVitals() {
		if v.GetCharacterId() == id {
			passive = v.GetPassivePerception()
		}
	}
	reads := q.reads(t)
	delete(reads, "Ana") // her own character's number is hers to read
	reads["Caio's session"], reads["Caio's stream"] = othersVitals(t, w, id)
	return reads, passive
}

// othersVitals has the master change the character's hit points and returns Caio's live session and the kinds of the
// events on his stream, neither of which may carry the character's vitals.
func othersVitals(t *testing.T, w *world, characterID string) (session, stream string) {
	t.Helper()
	ctx := t.Context()
	master, other := w.watchStream(w.master), w.watchStream(w.caio)
	must(w.master.play.AdjustCharacterVitals(ctx, rq(&playv1.AdjustCharacterVitalsRequest{
		CampaignId: w.campaign, CharacterId: characterID, IdempotencyKey: newKey(), ExpectedRevision: w.master.revisionOf(w, characterID), HitPointsCurrent: proto.Int32(5),
	})))
	w.settle(master, other)
	told := func(sw *streamWatcher) bool {
		for _, ev := range sw.since(0) {
			if ev.GetVitalsChanged().GetVitals().GetCharacterId() == characterID {
				return true
			}
		}
		return false
	}
	if !told(master) {
		t.Error("the master's stream never carried the change: the control is missing")
	}
	if told(other) {
		t.Error("another player's stream carries the character's vitals")
	}
	res := must(w.caio.play.GetLiveSession(ctx, rq(&playv1.GetLiveSessionRequest{CampaignId: w.campaign})))
	for _, v := range res.GetVitals() {
		if v.GetCharacterId() == characterID {
			t.Errorf("another player's live session carries the character's vitals: passive Perception %d", v.GetPassivePerception())
		}
	}
	return normalizeRead(readRevision.ReplaceAllString(jsonOf(res), `"revision":0`)), gameHints(other.since(0))
}

func TestRN20_APassivePerceptionChangesNothingAnotherPlayerReads(t *testing.T) {
	var without, with map[string]string
	var low, high int32
	t.Run("without the skill", func(t *testing.T) { without, low = passiveRead(t, "skill:history") })
	t.Run("with the skill", func(t *testing.T) { with, high = passiveRead(t, "skill:perception") })
	if high <= low {
		t.Fatalf("the master reads passive Perception %d and %d, want the second higher", low, high)
	}
	sameReads(t, without, with, "after the skill")
}
