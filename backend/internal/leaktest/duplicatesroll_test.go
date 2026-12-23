package leaktest

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The d20 of Mirror Image's duplicates (RN-20): everyone who sees the attack reads what came of it; its face and the
// number it needed are the master's and the attacker's player's. Here the attacker is the master's, so no player and no
// table screen reads either.

func TestTheFaceOfTheDuplicatesRollStaysWithTheAttackersSide(t *testing.T) {
	rt := newRollsTable(t)
	w, m := rt.world, rt.master
	rt.buildRows()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the table: %v", r)
		}
	}()
	const face, needed = 13, 6
	w.secrets.number("duplicates-face", face, "face")
	w.secrets.number("duplicates-needed", needed, "needed")
	must(m.lasting.AddLastingEffect(t.Context(), rq(&playv1.AddLastingEffectRequest{
		CampaignId: w.campaign, EncounterId: rt.encounter.GetId(), IdempotencyKey: newKey(), CatalogKey: "spell:mirror-image",
		TargetIds: []string{rt.ids[labelToren]}, CasterId: rt.ids[labelToren],
		Duration: &playv1.EffectDurationChoice{Kind: playv1.EffectDurationKind_EFFECT_DURATION_KIND_ROUNDS, Rounds: 10, AnchorCombatantId: rt.ids[labelToren]},
	})))
	rt.toTurn("Esqueleto")
	key := rt.optionsOf(m, "Esqueleto").GetAttackTargets()[0].GetAttackKey()
	rt.mustAttack(m, "Esqueleto", key, labelToren, []int32{5}, func(r *playv1.RollAttackRequest) { r.DuplicateD20Face = face })
	if got := rt.duplicatesOf(m); got.GetFace() != face || got.GetNeeded() != needed || !got.GetStruck() {
		t.Fatalf("the master reads %v, want the face %d and the number %d (the positive control)", got, face, needed)
	}
	for _, p := range []*person{rt.caio, rt.ana} {
		if got := rt.duplicatesOf(p); !got.GetStruck() || got.GetFace() != 0 || got.GetNeeded() != 0 {
			t.Errorf("%s reads %v, want that a duplicate took the attack and no number", p.name, got)
		}
	}
	rt.ask(t, "an attack on a duplicate")
}

// duplicatesOf is the duplicates' roll of the newest attack on Toren in the log p reads.
func (rt *rollsTable) duplicatesOf(p *person) *playv1.DuplicateRoll {
	var found *playv1.CombatLogEntry
	for _, r := range rt.logOf(p).GetRounds() {
		for _, en := range r.GetEntries() {
			if en.GetDuplicateRoll() != nil && en.GetTargetId() == rt.ids[labelToren] && en.GetSeq() > found.GetSeq() {
				found = en
			}
		}
	}
	return found.GetDuplicateRoll()
}
