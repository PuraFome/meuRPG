// Package nudge holds back a second signal that comes too soon: the master's nudge to a character (play) and the master's
// typing hint of a campaign (play/conversation).
package nudge

import (
	"cmp"
	"sync"
	"time"
)

// Cooldown is the shortest time between two nudges to the same character. Without it a
// master's double tap, or a stuck finger, would buzz a phone in a pocket over and over.
const Cooldown = 10 * time.Second

// Book remembers, in memory, when each id was last let through. The server runs one instance (docs/operations/README.md)
// and these signals are ephemeral, so a restart that forgets the times costs nothing. The zero value is ready to use.
type Book struct {
	// Wait is the shortest time between two signals of one id; zero means Cooldown.
	Wait time.Duration

	mu   sync.Mutex
	last map[string]time.Time
}

// Take says whether id may be let through at now and, if so, records it. Entries past the
// cooldown are dropped on the way, so the map never grows beyond the ids seen lately.
func (b *Book) Take(id string, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.last == nil {
		b.last = map[string]time.Time{}
	}
	wait := cmp.Or(b.Wait, Cooldown)
	for other, at := range b.last {
		if now.Sub(at) >= wait {
			delete(b.last, other)
		}
	}
	if _, waiting := b.last[id]; waiting {
		return false
	}
	b.last[id] = now
	return true
}
