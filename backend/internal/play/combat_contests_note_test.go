package play

import (
	"encoding/json"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
)

// The notes of a roll follow the hiding rule (RN-10): a hidden note, and a note stored with no judgement of its source, reads "Outra fonte" to a reader but the master, keeps its
// advantage or disadvantage and, for a bonus, its value; the master reads it in full. The judgement is stored with the note, so a roll
// read after it was written follows the rule too.
func TestRollNotesFollowTheHidingRule(t *testing.T) {
	t.Parallel()
	poisoned := contestrule.Note{Kind: contestrule.NotePoisoned, Label: contestrule.LabelPoisoned}
	effect := contestrule.Note{Kind: "effect", Label: "Efeito ativo", Adv: true}
	bonus := contestrule.Note{Kind: contestrule.NoteEffectBonus, Label: "Marca", Value: 3}
	hide := func(n contestrule.Note) contestrule.Note { return n.Judged(true) }
	show := func(n contestrule.Note) contestrule.Note { return n.Judged(false) }
	cases := []struct {
		name   string
		note   contestrule.Note
		master *playv1.RollNote
		reader *playv1.RollNote
	}{
		{"a shown circumstance", show(poisoned), &playv1.RollNote{Kind: contestrule.NotePoisoned, LabelPt: contestrule.LabelPoisoned}, &playv1.RollNote{Kind: contestrule.NotePoisoned, LabelPt: contestrule.LabelPoisoned}},
		{"a hidden disadvantage", hide(poisoned), &playv1.RollNote{Kind: contestrule.NotePoisoned, LabelPt: contestrule.LabelPoisoned}, &playv1.RollNote{Kind: "other", LabelPt: otherSourceTx}},
		{"a hidden advantage", hide(effect), &playv1.RollNote{Kind: "effect", LabelPt: "Efeito ativo", Advantage: true}, &playv1.RollNote{Kind: "other", LabelPt: otherSourceTx, Advantage: true}},
		{"a shown bonus", show(bonus), &playv1.RollNote{Kind: contestrule.NoteEffectBonus, LabelPt: "Marca +3"}, &playv1.RollNote{Kind: contestrule.NoteEffectBonus, LabelPt: "Marca +3"}},
		// A note stored with no judgement reads as hidden to the reader, with its advantage and its bonus's value, and in full to the master.
		{"a circumstance with no judgement stored", poisoned, &playv1.RollNote{Kind: contestrule.NotePoisoned, LabelPt: contestrule.LabelPoisoned}, &playv1.RollNote{Kind: "other", LabelPt: otherSourceTx}},
		{"an advantage with no judgement stored", effect, &playv1.RollNote{Kind: "effect", LabelPt: "Efeito ativo", Advantage: true}, &playv1.RollNote{Kind: "other", LabelPt: otherSourceTx, Advantage: true}},
		{"a bonus with no judgement stored", bonus, &playv1.RollNote{Kind: contestrule.NoteEffectBonus, LabelPt: "Marca +3"}, &playv1.RollNote{Kind: contestrule.NoteEffectBonus, LabelPt: otherSourceTx + " +3"}},
		{"the roller's own Inspiração with no judgement stored", contestrule.Note{Kind: contestrule.NoteFavor, Label: contestrule.LabelFavor, Adv: true}, &playv1.RollNote{Kind: contestrule.NoteFavor, LabelPt: contestrule.LabelFavor, Advantage: true}, &playv1.RollNote{Kind: contestrule.NoteFavor, LabelPt: contestrule.LabelFavor, Advantage: true}},
		{"a hidden bonus", hide(bonus), &playv1.RollNote{Kind: contestrule.NoteEffectBonus, LabelPt: "Marca +3"}, &playv1.RollNote{Kind: contestrule.NoteEffectBonus, LabelPt: otherSourceTx + " +3"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			stored, err := json.Marshal(c.note)
			if err != nil {
				t.Fatalf("Marshal() error = %v", err)
			}
			var back contestrule.Note
			if err := json.Unmarshal(stored, &back); err != nil {
				t.Fatalf("Unmarshal() error = %v", err)
			}
			for _, r := range []struct {
				who    string
				master bool
				want   *playv1.RollNote
			}{{"the master", true, c.master}, {"the reader", false, c.reader}} {
				if got := back.Proto(r.master); got.GetKind() != r.want.GetKind() || got.GetLabelPt() != r.want.GetLabelPt() || got.GetAdvantage() != r.want.GetAdvantage() {
					t.Errorf("%s reads %v from the stored note %s, want %v", r.who, got, stored, r.want)
				}
			}
		})
	}
}
