package leaktest

import (
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The passive Perception of a character is the master's to read in the party, and its own player's: it changes
// nothing of what another player or the table screen reads (RN-20).

// passiveRead gives Ana's character the skill and reads what everyone is told, with the number the master reads for
// her character beside it.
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
	return reads, passive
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
