package conversation

import (
	"testing"
	"time"
)

// The typing hint of a campaign waits typingCooldown, not the nudge's ten seconds.
func TestNewMessageDepsTypingWait(t *testing.T) {
	t.Parallel()
	d := NewMessageDeps(MessagesConfig{})
	at := time.Date(2026, 10, 11, 20, 0, 0, 0, time.UTC)
	if !d.typing.Take("c", at) {
		t.Fatal("the first hint was held back")
	}
	if d.typing.Take("c", at.Add(2*time.Second-time.Millisecond)) {
		t.Error("a hint inside two seconds was let through")
	}
	if !d.typing.Take("c", at.Add(2*time.Second)) {
		t.Error("a hint after two seconds was held back")
	}
}
