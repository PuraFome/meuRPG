package featurestate

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFeatureStateReadsBadDocumentsAsEmpty(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"", "null", "not json", "[]", `"x"`, `{"a":1}`} {
		if got := Read([]byte(raw)); len(got) != 0 {
			t.Errorf("Read(%q) = %v, want empty", raw, got)
		}
	}
	if got := Read(nil); got == nil {
		t.Error("Read(nil) = nil, want a map that can be written")
	}
}

func TestFeatureStateRoundTrip(t *testing.T) {
	t.Parallel()
	now := Now{Turn: "2:x", Round: 2}
	fs := State{}
	fs.Set("a", now.TurnEntry())
	fs.Set("b", Entry{S: ScopeRound, At: "2", N: 2, C: "fire"})
	again := Read(fs.Bytes())
	if len(again) != 2 || again["a"] != now.TurnEntry() || again["b"] != (Entry{S: ScopeRound, At: "2", N: 2, C: "fire"}) {
		t.Errorf("round trip = %v", again)
	}
	if got := string(State{}.Bytes()); got != "{}" {
		t.Errorf("empty state = %s, want {}", got)
	}
	if got, _ := json.Marshal(now.TurnEntry()); string(got) != `{"s":"turn","at":"2:x","n":1}` {
		t.Errorf("entry = %s, want no c when there is no choice", got)
	}
}

func TestFeatureStateEntriesExpireByTheirMark(t *testing.T) {
	t.Parallel()
	now := Now{Turn: "3:abc", Round: 3}
	fs := State{
		"turn":       {S: ScopeTurn, At: "3:abc", N: 1},
		"turnOld":    {S: ScopeTurn, At: "3:def", N: 1},
		"round":      {S: ScopeRound, At: "3", N: 1},
		"roundOld":   {S: ScopeRound, At: "2", N: 1},
		"combat":     {S: ScopeCombat, N: 1},
		"noUses":     {S: ScopeCombat, N: 0},
		"strangeKey": {S: "rest", At: "", N: 1},
	}
	for key, want := range map[string]bool{"turn": true, "turnOld": false, "round": true, "roundOld": false, "combat": true, "noUses": false, "strangeKey": false, "absent": false} {
		if _, got := fs.Live(key, now); got != want {
			t.Errorf("live(%q) = %v, want %v", key, got, want)
		}
	}
	// The next turn of the same round: the turn's entry is stale, the round's is not.
	next := Now{Turn: "3:def", Round: 3}
	if _, ok := fs.Live("turn", next); ok {
		t.Error("an entry of the turn is live in the next turn")
	}
	if _, ok := fs.Live("round", next); !ok {
		t.Error("an entry of the round is stale in the same round")
	}
	fs.Prune(now)
	if len(fs) != 3 {
		t.Errorf("after prune = %v, want the three live ones", fs)
	}
	// Used is the once-per-turn mark: an entry of the round or the combat is a count of uses, not a mark.
	if !fs.Used("turn", now) || fs.Used("round", now) || fs.Used("combat", now) {
		t.Errorf("used: turn %v round %v combat %v, want only the turn's", fs.Used("turn", now), fs.Used("round", now), fs.Used("combat", now))
	}
}

func TestFeatureStateLimits(t *testing.T) {
	t.Parallel()
	fs := State{}
	for i := range MaxKeys {
		fs.Set(strings.Repeat("k", 10)+string(rune('A'+i/26))+string(rune('a'+i%26)), Entry{S: ScopeCombat, N: 1})
	}
	if err := fs.Validate(); err != nil {
		t.Fatalf("a document of %d keys is refused: %v", MaxKeys, err)
	}
	fs.Set("one-too-many", Entry{S: ScopeCombat, N: 1})
	if fs.Validate() == nil {
		t.Error("a document of 65 keys is accepted")
	}
	if (State{strings.Repeat("k", MaxKey): {S: ScopeCombat, N: 1}}).Validate() != nil {
		t.Error("a key of the longest length is refused")
	}
	if (State{strings.Repeat("k", MaxKey+1): {S: ScopeCombat, N: 1}}).Validate() == nil {
		t.Error("a key of 81 characters is accepted")
	}
	if (State{"": {S: ScopeCombat, N: 1}}).Validate() == nil {
		t.Error("an empty key is accepted")
	}
	big := State{"a": {S: ScopeCombat, N: 1, C: strings.Repeat("x", MaxBytes)}}
	if big.Validate() == nil {
		t.Error("a document over the size is accepted")
	}
}
