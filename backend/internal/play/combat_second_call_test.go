package play

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/authz"
)

// The transaction of a damage roll may be tried again (db.InTx), so a try never changes the typed parts the call was
// given: each one reads the "second" sum.
func TestEveryTryOfADamageRollReadsTheSameTypedParts(t *testing.T) {
	t.Parallel()
	call := damageCall{typedParts: typedSums{byPart: map[string]int{partWeapon: 2, "second": 5}}}
	for try := range 2 {
		f := newDamageFlow(nil, &combatTx{replay: &replayState{}}, authz.Membership{}, nil, call, &damageOut{})
		if err := f.chooseSecond(t.Context()); err != nil {
			t.Fatalf("try %d: chooseSecond() error = %v", try, err)
		}
		if got, ok := call.typedParts.byPart["second"]; !ok || got != 5 {
			t.Fatalf("try %d: the call's second sum = %d (there: %v), want it kept", try, got, ok)
		}
		if _, ok := f.call.typedParts.byPart["second"]; ok {
			t.Errorf("try %d: the flow still has the second sum among the hit's parts", try)
		}
	}
}
