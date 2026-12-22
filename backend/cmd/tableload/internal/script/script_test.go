package script_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/PuraFome/meuRPG/backend/cmd/tableload/internal/script"
)

func turns(seed int64, n int) []script.Turn {
	s := script.New(seed)
	var out []script.Turn
	for range n {
		out = append(out, s.Next())
	}
	return out
}

func TestSameSeedSameScript(t *testing.T) {
	if !reflect.DeepEqual(turns(3, 40), turns(3, 40)) {
		t.Fatal("one seed gave two scripts")
	}
	if reflect.DeepEqual(turns(3, 40), turns(4, 40)) {
		t.Fatal("two seeds gave one script")
	}
}

func TestATurnTakesTwentyToFortySeconds(t *testing.T) {
	outOfTurn := 0
	for _, turn := range turns(1, 200) {
		total := turn.Think + turn.Move + turn.Act
		if total < 20*time.Second || total > 40*time.Second {
			t.Fatalf("a turn takes %s", total)
		}
		if turn.OutOfTurn {
			outOfTurn++
		}
	}
	if outOfTurn == 0 || outOfTurn > 60 {
		t.Errorf("out of turn %d times in 200", outOfTurn)
	}
}
