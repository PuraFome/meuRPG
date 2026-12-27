package play

import (
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// savedRoll is a written save: the d20s as the event keeps them (b is 0 for one die), rolled again by Lucky and with a
// Bardic Inspiration die.
func savedRoll(d20, b, counted int32) actionEvent {
	ev := actionEvent{Reaction: &reactionEvent{SaveDC: 13, SaveBonus: 2, Kept: true, Spell: "spell:bless", AutoFail: true, LandCol: 3, LandRow: 4, NoRoom: true}}
	ev.D20, ev.D20B, ev.Counted, ev.Total, ev.Physical = d20, b, counted, 19, true
	ev.Resisted, ev.ResistLeft = true, 2
	ev.Lucky = &luckyReroll{Index: 0, From: 1, To: 17}
	ev.Res = &resourceEvent{Kind: resBardicUse, Sides: 8, Face: 5}
	return ev
}

// The reading of a written save back: the dice in the order they were rolled; the concentration's says which counted, the
// mount's does not; a save with no d20 has no roll.
func TestTheResultOfAWrittenSaveReadsItsDiceBack(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		d20, b, counted int32
		faces           []int32
	}{
		"one d20":                   {17, 0, 0, []int32{17}},
		"two, the first counted":    {17, 4, 0, []int32{17, 4}},
		"two, the second counted":   {17, 4, 1, []int32{4, 17}},
		"no d20, kept with no roll": {0, 0, 0, nil},
	} {
		ev := savedRoll(c.d20, c.b, c.counted)
		mount := &playv1.MountSaveResult{Dc: 13, Held: true, AutoFail: true, LandedCol: 3, LandedRow: 4, NoRoomNextToMount: true}
		conc := &playv1.ConcentrationSaveResult{Dc: 13, Kept: true, SpellKey: "spell:bless", Resisted: true, ResistedLeft: 2}
		if c.faces != nil {
			roll := &playv1.DiceRoll{
				DiceCount: clamp32(len(c.faces), 1, 2), DiceSides: 20, Faces: c.faces, Modifier: 2, Total: 19, Physical: true,
				Rerolled: ev.Lucky.Proto(),
			}
			bonus := []*playv1.BonusDie{{SourceKey: bardicInspirationFt, Sides: 8, Face: 5, Used: true}}
			mount.Save, mount.BonusDice = roll, bonus
			counted, _ := proto.Clone(roll).(*playv1.DiceRoll)
			counted.CountedIndex = c.counted
			conc.Save, conc.BonusDice = counted, bonus
		}
		if got := mountSaveResultOf(ev); !proto.Equal(got, mount) {
			t.Errorf("%s: mountSaveResultOf() = %v, want %v", name, got, mount)
		}
		if got := concentrationResultOf(ev); !proto.Equal(got, conc) {
			t.Errorf("%s: concentrationResultOf() = %v, want %v", name, got, conc)
		}
	}
}
