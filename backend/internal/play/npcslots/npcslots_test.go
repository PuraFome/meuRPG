package npcslots

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

func TestTheTableListsEveryLevelAndThePactSlotsLast(t *testing.T) {
	t.Parallel()
	st := link.ReactionStats{SlotsTotal: [9]int{4, 0, 1}, PactLevel: 2, PactSlots: 2}
	got := Table(st, Used([]byte(`{"1":1,"3":2,"pact":1,"res:x":1}`)))
	type row struct {
		level, free, total int32
		pact               bool
	}
	want := []row{{level: 1, free: 3, total: 4}, {level: 3, free: 0, total: 1}, {level: 2, free: 1, total: 2, pact: true}}
	if len(got) != len(want) {
		t.Fatalf("Table() = %v, want %d rows", got, len(want))
	}
	for i, w := range want {
		if g := (row{level: got[i].GetLevel(), free: got[i].GetFree(), total: got[i].GetTotal(), pact: got[i].GetPact()}); g != w {
			t.Errorf("row %d = %+v, want %+v", i, g, w)
		}
	}
}

func TestACasterWithNoSlotsHasNoRow(t *testing.T) {
	t.Parallel()
	if got := Table(link.ReactionStats{}, Used(nil)); got != nil {
		t.Errorf("Table() = %v, want none", got)
	}
}
