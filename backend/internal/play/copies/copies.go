// Package copies gives the labels of the copies of a creature in a combat ("Goblin 1", "Goblin 2"), over plain values.
package copies

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/PuraFome/meuRPG/backend/internal/platform/names"
)

// MaxLabel is the longest combatant label, in characters.
const MaxLabel = 40

// numberedCopy says whether label is base and a number, "Goblin 2": another
// creature whose name only begins with base ("Goblin Boss") is not a copy.
func numberedCopy(label, base string) bool {
	n, ok := strings.CutPrefix(label, base+" ")
	if !ok || n == "" {
		return false
	}
	_, err := strconv.ParseUint(n, 10, 32)
	return err == nil
}

// Labels gives the labels of count copies of an NPC called name: the
// plain name for a single one that stands alone, "Goblin 1", "Goblin 2"...
// otherwise, continuing after the labels the combat already has (taken) so
// two never share one. It adds what it gives to taken. A long name is cut to
// leave room for the number.
func Labels(name string, count int, taken map[string]bool) []string {
	base := name
	if utf8.RuneCountInString(base) > MaxLabel-4 {
		base = string([]rune(base)[:MaxLabel-4])
	}
	// A single copy keeps the plain name only when no other copy is there.
	others := false
	for label := range taken {
		if label == base || numberedCopy(label, base) {
			others = true
		}
	}
	if count == 1 && !others {
		taken[base] = true
		return []string{base}
	}
	n := 1
	if taken[base] {
		n = 2 // "Goblin" is there already: the next one is "Goblin 2"
	}
	out := make([]string, 0, count)
	for ; len(out) < count; n++ {
		if label := base + " " + strconv.Itoa(n); !taken[label] {
			out = append(out, label)
			taken[label] = true
		}
	}
	return out
}

// SummonNames reads the names a casting gives its creatures: none, or one for
// each, each 1 to 40 characters on one line (a blank one takes the creature's
// name). The error is a bad argument of the request.
func SummonNames(raw []string, n int) ([]string, error) {
	if len(raw) == 0 {
		return make([]string, n), nil
	}
	if len(raw) != n {
		return nil, errors.New("summon.names must be empty or have one name for each creature")
	}
	out := make([]string, n)
	for i, r := range raw {
		if r == "" {
			continue
		}
		name, err := names.Clean(r, 40)
		if err != nil {
			return nil, fmt.Errorf("summon.names[%d] %w", i, err)
		}
		out[i] = name
	}
	return out, nil
}
