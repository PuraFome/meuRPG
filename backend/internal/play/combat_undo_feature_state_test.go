package play

import (
	"fmt"
	"strings"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/featurestate"
)

// featureStateOf reads the feature_state of a combatant.
func (a *armed) featureStateOf(t *testing.T, label string) featurestate.State {
	t.Helper()
	var raw []byte
	if err := a.h.pool.QueryRow(t.Context(), `SELECT feature_state FROM combatants WHERE id = $1`, a.id(t, label)).Scan(&raw); err != nil {
		t.Fatalf("read the feature state of %s: %v", label, err)
	}
	return featurestate.Read(raw)
}

func (a *armed) writeFeatureState(t *testing.T, label string, fs featurestate.State) {
	t.Helper()
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE combatants SET feature_state = $2::jsonb WHERE id = $1`, a.id(t, label), string(fs.Bytes())); err != nil {
		t.Fatalf("write the feature state of %s: %v", label, err)
	}
}

// TestUndoOfAnEventWithOnceBeforePutsTheOldMarksBack: a damage roll written before the feature state kept the marks of the
// attacker in once_before (Sneak Attack, Colossus Slayer and the table's marks); its undo puts them back as entries of
// the turn, and the marks the old table before did not hold go.
func TestUndoOfAnEventWithOnceBeforePutsTheOldMarksBack(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.threeAndAGoblin(t)
	turn := extrasTurnKey(e)
	used := featurestate.Entry{S: featurestate.ScopeTurn, At: turn, N: 1}
	for _, tt := range []struct {
		name string
		ev   onceMarks
		want featurestate.State
	}{
		{
			"the old marks all back",
			onceMarks{Colossus: turn, Table: map[string]string{"giant": turn}, TableChanged: true},
			featurestate.State{featurestate.ColossusSlayer: used, "giant": used},
		},
		{
			"no table change leaves the table's marks",
			onceMarks{},
			featurestate.State{"giant": used, "ember": used},
		},
		{
			"an empty table before takes the table's marks away",
			onceMarks{Sneak: turn, Table: map[string]string{}, TableChanged: true},
			featurestate.State{featurestate.SneakAttack: used},
		},
	} {
		a.writeFeatureState(t, "Toren", featurestate.State{featurestate.SneakAttack: used, "giant": used, "ember": used})
		ev := tt.ev
		if _, err := a.takeBackAs(t, e, eventDamageRolled, actionEvent{Actor: a.id(t, "Toren"), Target: a.id(t, "Goblin"), Pending: newKey(), OnceBefore: &ev}); err != nil {
			t.Fatalf("%s: takeBack() error = %v", tt.name, err)
		}
		got := a.featureStateOf(t, "Toren")
		if len(got) != len(tt.want) {
			t.Errorf("%s: feature_state = %v, want %v", tt.name, got, tt.want)
			continue
		}
		for k, w := range tt.want {
			if got[k] != w {
				t.Errorf("%s: feature_state[%s] = %v, want %v", tt.name, k, got[k], w)
			}
		}
	}
}

// TestUndoPutsBackTheEntryOfEachKeyTheRollMarked: a nil entry in feature_before is a key the roll found absent (it goes), an
// entry is put back as it was.
func TestUndoPutsBackTheEntryOfEachKeyTheRollMarked(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.threeAndAGoblin(t)
	turn := extrasTurnKey(e)
	used := featurestate.Entry{S: featurestate.ScopeTurn, At: turn, N: 1}
	before := featurestate.Entry{S: featurestate.ScopeTurn, At: turn, N: 1, C: "fire"}
	a.writeFeatureState(t, "Toren", featurestate.State{featurestate.SneakAttack: used, "giant": used, "other": {S: featurestate.ScopeCombat, N: 2}})
	ev := actionEvent{Actor: a.id(t, "Toren"), Target: a.id(t, "Goblin"), Pending: newKey(), FeatureBefore: map[string]*featurestate.Entry{featurestate.SneakAttack: nil, "giant": &before}}
	if _, err := a.takeBackAs(t, e, eventDamageRolled, ev); err != nil {
		t.Fatalf("takeBack() error = %v", err)
	}
	got := a.featureStateOf(t, "Toren")
	if _, ok := got[featurestate.SneakAttack]; ok || got["giant"] != before || got["other"] != (featurestate.Entry{S: featurestate.ScopeCombat, N: 2}) || len(got) != 2 {
		t.Errorf("feature_state = %v, want giant put back, sneak_attack gone and the other key alone", got)
	}
}

// The largest document Go lets through (64 keys of 80 characters, entries with a choice, at most featurestate.MaxBytes compact)
// is accepted by the database too: the column checks the text jsonb gives back, which has spaces after every colon and comma.
func TestTheLargestFeatureStateGoAcceptsIsAcceptedByTheDatabase(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	_ = a.threeAndAGoblin(t)
	build := func(n int) featurestate.State {
		fs := featurestate.State{}
		for i := range featurestate.MaxKeys {
			key := fmt.Sprintf("%0*d", featurestate.MaxKey, i)
			fs[key] = featurestate.Entry{S: featurestate.ScopeRound, At: "12", N: 1, C: strings.Repeat("x", n)}
		}
		return fs
	}
	n := 0
	for build(n+1).Validate() == nil {
		n++
	}
	fs := build(n)
	if err := fs.Validate(); err != nil {
		t.Fatalf("the document of choices of %d characters is refused: %v", n, err)
	}
	if len(fs) != featurestate.MaxKeys || len(fs.Bytes()) <= featurestate.MaxBytes-featurestate.MaxKeys {
		t.Fatalf("the document has %d keys and %d bytes: not the largest Go accepts", len(fs), len(fs.Bytes()))
	}
	a.writeFeatureState(t, "Toren", fs) // fails the test when the database refuses it
	if got := a.featureStateOf(t, "Toren"); len(got) != featurestate.MaxKeys {
		t.Errorf("the state read back has %d keys, want %d", len(got), featurestate.MaxKeys)
	}
}
