// Package autopass says which reaction windows pass by themselves and since when they wait (RN-31), times that wait (End, Due,
// Clock), and tells the idempotency key of that automatic pass: the key the master's screen sends with "Deixar passar" when the
// wait ends (web/src/app/core/combat/reaction-autopass.ts, autoPassKey). The key is made of the window's id and of the moment its
// turn came, so a window asked again (an undo) is a new pass and not the retry of the old one.
package autopass

import (
	"fmt"
	"strings"
	"time"

	"github.com/PuraFome/meuRPG/backend/internal/rules/reaction"
)

// The digits of a UUID that stay as they are when the key is made: its version and variant ones.
const (
	versionAt = 14
	variantAt = 19
)

const hexDigits = "0123456789abcdef"

// tail is where the last group of a UUID begins: 12 hex digits, which hold a Unix time in milliseconds.
const (
	tailAt = 24
	uuidTo = 36
)

// Key is the idempotency key of the automatic pass of a window that began to wait at start (an opportunity offer alike): the
// window's id with every hex digit flipped (d -> 15-d), but the version and variant ones, then its last 12 digits XOR start in
// Unix milliseconds (floored) written as 12 hex digits. It is the derivation of autoPassKey on the web.
func Key(windowID string, start time.Time) string {
	b := []byte(strings.ToLower(windowID))
	for i, ch := range b {
		if i == versionAt || i == variantAt {
			continue
		}
		if d := strings.IndexByte(hexDigits, ch); d >= 0 {
			b[i] = hexDigits[15-d]
		}
	}
	if len(b) == uuidTo {
		ms := fmt.Sprintf("%012x", uint64(start.UnixMilli())%(1<<48))
		for i := range uuidTo - tailAt {
			b[tailAt+i] = hexDigits[strings.IndexByte(hexDigits, b[tailAt+i])^strings.IndexByte(hexDigits, ms[i])]
		}
	}
	return string(b)
}

// Is says the key is the automatic pass of the window that began to wait at start, case apart.
func Is(windowID, key string, start time.Time) bool {
	return key != "" && strings.EqualFold(key, Key(windowID, start))
}

// Opportunity is the kind of an opportunity-attack offer, which is not a row of reaction_windows.
const Opportunity reaction.Kind = "opportunity"

// passes are the reactions a player may leave unanswered, so that not answering is "Deixar passar", the opportunity attack
// among them: never a saving throw, a contest or the master's check. This table alone says it: the web reads the start.
var passes = map[reaction.Kind]bool{
	reaction.Shield: true, reaction.UncannyDodgeKind: true, reaction.HellishRebukeKind: true, reaction.CounterspellKind: true,
	reaction.CuttingWords: true, reaction.DeflectKind: true, reaction.ManeuverReduceKind: true, reaction.ProtectionKind: true,
	reaction.FeatherFall: true, reaction.SlowFall: true, reaction.Readied: true, reaction.Feature: true, Opportunity: true,
}

// Facts is what decides whether an open window passes by itself.
type Facts struct {
	Kind reaction.Kind
	// Turn: its turn to be answered has come and its action waits for nothing else. Player: the reactor is a player's character,
	// or, for an opportunity offer alone, a player's creature.
	Turn, Player, SecondStep, Hidden, Quiet bool
}

// Opened is when the wait of a window that passes by itself began (at, when its turn came), nil for one that does not.
func (f Facts) Opened(at time.Time) *time.Time {
	if !passes[f.Kind] || !f.Turn || !f.Player || f.SecondStep || f.Hidden || f.Quiet {
		return nil
	}
	return &at
}
