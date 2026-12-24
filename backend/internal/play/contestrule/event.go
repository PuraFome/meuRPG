package contestrule

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Event is what a contest or a special action adds to the event it writes: the
// contest or attempt, and what the log says. IDs and keys only.
type Event struct {
	// ContestID is the contest, the hide attempt or the group check the event is about.
	ContestID string `json:"contest_id,omitempty"`
	Purpose   string `json:"purpose,omitempty"`
	// Line is the log line the event is, a Line* value; empty when it is none.
	Line string `json:"line,omitempty"`
	// Waiting says the contest waits for its defender after this event.
	Waiting bool `json:"waiting,omitempty"`
	// HelpID is the Help the event made or cleared.
	HelpID string `json:"help_id,omitempty"`
	// Surprised is the state a surprise_set event set.
	Surprised bool `json:"surprised,omitempty"`
}

// The log lines of a contest (ContestLogLine), as an event keeps them.
const (
	LineGrappled        = "grappled"
	LineGrappleFailed   = "grapple_failed"
	LineShoveProne      = "shove_prone"
	LineShovePushed     = "shove_pushed"
	LineShoveStays      = "shove_stays"
	LineShoveFailed     = "shove_failed"
	LineEscaped         = "escaped"
	LineEscapeFailed    = "escape_failed"
	LineClosed          = "closed"
	LineReleased        = "released"
	LineHideTried       = "hide_tried"
	LineHideTriedNPC    = "hide_tried_npc" // an NPC's: the players who see it read it too
	LineHideApplied     = "hide_applied"
	LineHideRefused     = "hide_refused"
	LineHelped          = "helped"
	lineSurprised       = "surprised"
	lineSurpriseCleared = "surprise_cleared"
)

// LineProto is how the API spells each log line an event keeps.
var LineProto = map[string]playv1.ContestLogLine{
	LineGrappled: playv1.ContestLogLine_CONTEST_LOG_LINE_GRAPPLED, LineGrappleFailed: playv1.ContestLogLine_CONTEST_LOG_LINE_GRAPPLE_FAILED,
	LineShoveProne: playv1.ContestLogLine_CONTEST_LOG_LINE_SHOVE_PRONE, LineShovePushed: playv1.ContestLogLine_CONTEST_LOG_LINE_SHOVE_PUSHED,
	LineShoveStays: playv1.ContestLogLine_CONTEST_LOG_LINE_SHOVE_STAYS, LineShoveFailed: playv1.ContestLogLine_CONTEST_LOG_LINE_SHOVE_FAILED,
	LineEscaped: playv1.ContestLogLine_CONTEST_LOG_LINE_ESCAPED, LineEscapeFailed: playv1.ContestLogLine_CONTEST_LOG_LINE_ESCAPE_FAILED,
	LineClosed: playv1.ContestLogLine_CONTEST_LOG_LINE_CLOSED, LineReleased: playv1.ContestLogLine_CONTEST_LOG_LINE_RELEASED,
	LineHideTried: playv1.ContestLogLine_CONTEST_LOG_LINE_HIDE_TRIED, LineHideApplied: playv1.ContestLogLine_CONTEST_LOG_LINE_HIDE_APPLIED,
	LineHideRefused: playv1.ContestLogLine_CONTEST_LOG_LINE_HIDE_REFUSED, LineHelped: playv1.ContestLogLine_CONTEST_LOG_LINE_HELPED,
	lineSurprised: playv1.ContestLogLine_CONTEST_LOG_LINE_SURPRISED, lineSurpriseCleared: playv1.ContestLogLine_CONTEST_LOG_LINE_SURPRISE_CLEARED,
	LineHideTriedNPC: playv1.ContestLogLine_CONTEST_LOG_LINE_HIDE_TRIED,
}

// MasterOnlyLines are the log lines only the master reads: a character's Hide, what the master
// decided of any hide, and the surprise (RN-10, RN-20).
var MasterOnlyLines = []string{LineHideTried, LineHideApplied, LineHideRefused, lineSurprised, lineSurpriseCleared, LineClosed}
