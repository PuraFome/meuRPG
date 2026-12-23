// Package featurestate is the state of the features of a combatant as the column keeps it (combatants.feature_state,
// docs/architecture/play/feature-state.md): the entries, when they hold and the limits of the document.
package featurestate

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

// The scopes of an entry: how long its mark holds.
const (
	ScopeTurn   = "turn"   // the turn: the mark is turnKey
	ScopeRound  = "round"  // the round: the mark is the round number
	ScopeCombat = "combat" // the whole combat: no mark
)

// The keys of the SRD features that were columns of their own before the state.
const (
	SneakAttack    = "sneak_attack"
	ColossusSlayer = "colossus_slayer"
)

// useStatePrefix starts the key of a UseFeature entry: "use:<action key>". A table feature can have a use and an
// extra_damage under the same key, and the two states must not meet.
const useStatePrefix = "use:"

// UseStateKey is the key the uses of an action are counted under.
func UseStateKey(actionKey string) string { return useStatePrefix + actionKey }

// The limits of a document; the database check holds the size too (00329).
const (
	MaxKeys  = 64
	MaxKey   = 80
	MaxBytes = 8192
)

// Entry is the state of one feature: its scope (S), the mark that says when it was written (At), the uses since (N,
// at least 1) and the choice made with it (C, left out when there is none).
type Entry struct {
	S  string `json:"s"`
	At string `json:"at"`
	N  int32  `json:"n"`
	C  string `json:"c,omitempty"`
}

// State is the document: the entries by feature key.
type State map[string]Entry

// Now is the moment an entry is read against: the turn's key and the round of the encounter.
type Now struct {
	Turn  string
	Round int32
}

// TurnEntry is an entry of scope turn for the moment, with one use.
func (n Now) TurnEntry() Entry {
	return Entry{S: ScopeTurn, At: n.Turn, N: 1}
}

// Live says the entry still holds at the moment: it has a known scope and at least one use, and its mark is the one of now.
func (e Entry) Live(now Now) bool {
	if e.N < 1 {
		return false
	}
	switch e.S {
	case ScopeTurn:
		return e.At == now.Turn
	case ScopeRound:
		return e.At == strconv.Itoa(int(now.Round))
	case ScopeCombat:
		return true
	}
	return false
}

// Read reads the column; no document, a bad one or one that is not an object is an empty state.
func Read(raw []byte) State {
	out := State{}
	if len(raw) == 0 || json.Unmarshal(raw, &out) != nil || out == nil {
		return State{}
	}
	return out
}

// Live is the entry of the key when it still holds at now; a stale or absent one reads as empty (false).
func (fs State) Live(key string, now Now) (Entry, bool) {
	e, ok := fs[key]
	if !ok || !e.Live(now) {
		return Entry{}, false
	}
	return e, true
}

// Used says the feature has an entry of the turn that holds at now: the once-per-turn mark. An entry of another scope is a
// count of uses, not a mark.
func (fs State) Used(key string, now Now) bool {
	e, ok := fs.Live(key, now)
	return ok && e.S == ScopeTurn
}

// Set puts the entry of the key; the document is checked when it is written (validate).
func (fs State) Set(key string, e Entry) {
	fs[key] = e
}

// Del takes the entry of the key out.
func (fs State) Del(key string) {
	delete(fs, key)
}

// Prune drops the entries that no longer hold at now.
func (fs State) Prune(now Now) {
	for k, e := range fs {
		if !e.Live(now) {
			delete(fs, k)
		}
	}
}

// Bytes is the document as the column stores it.
func (fs State) Bytes() []byte {
	if len(fs) == 0 {
		return []byte("{}")
	}
	b, err := json.Marshal(fs)
	if err != nil {
		return []byte("{}")
	}
	return b
}

// Validate refuses a document the database would: too many keys, an empty or long key, a document over the size.
func (fs State) Validate() error {
	if len(fs) > MaxKeys {
		return fmt.Errorf("the feature state has %d keys, at most %d", len(fs), MaxKeys)
	}
	for k := range fs {
		if k == "" || len(k) > MaxKey {
			return fmt.Errorf("the feature state key %q is empty or over %d characters", k, MaxKey)
		}
	}
	if n := len(fs.Bytes()); n > MaxBytes {
		return errors.New("the feature state is " + strconv.Itoa(n) + " bytes, at most " + strconv.Itoa(MaxBytes))
	}
	return nil
}
