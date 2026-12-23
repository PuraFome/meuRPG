package play

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The keys a request may name: an attack's is as long as a row's, a held spell's is a spell's unless it is a
// cantrip's line of the combatant.
func TestALongAttackKeyIsReadAsARows(t *testing.T) {
	t.Parallel()
	id := uuid.NewString()
	read := func(key string) error {
		_, err := readAttackIDs(&playv1.RollAttackRequest{IdempotencyKey: uuid.NewString(), EncounterId: id, AttackerId: id, TargetId: id, AttackKey: key})
		return err
	}
	if err := read(strings.Repeat("a", rules.MaxAttackKeyLen)); err != nil {
		t.Errorf("a key of the longest length: %v", err)
	}
	if err := read(strings.Repeat("a", rules.MaxAttackKeyLen+1)); err == nil {
		t.Error("a key over the longest length was read")
	}
}

func TestReadyTakesALongKeyOnlyOfACantripsLine(t *testing.T) {
	t.Parallel()
	long := "spell:" + strings.Repeat("a", 60) + "@mesa@pseudo:feature:" + strings.Repeat("b", 60) + "@mesa"
	line := &rulesv1.AttackOption{Attack: &rulesv1.Attack{Key: long, CastSpellKey: rules.CantripSpellKey(long)}}
	check := func(key string) error {
		f := &readyFlow{
			take: &takeActionFlow{opts: &rulesv1.TurnOptions{Attacks: []*rulesv1.AttackOption{line}}},
			call: readyCall{kind: readiedSpell, spellKey: key},
		}
		return f.checkAction()
	}
	if err := check(long); err != nil {
		t.Errorf("the cantrip's line of %d characters: %v", len(long), err)
	}
	if err := check(long + "x"); err == nil {
		t.Error("a long key that is no line was taken")
	}
}
