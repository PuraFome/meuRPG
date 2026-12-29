package rules

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// StaysPt is the line that says until when a summoned creature stays ("Fica por até 1 hora."), from its summon's
// duration; "" when the duration is no time.
func (d TableDuration) StaysPt() string {
	units := map[string][2]string{
		DurationRound: {"rodada", "rodadas"}, DurationMinute: {"minuto", "minutos"},
		DurationHour: {"hora", "horas"}, DurationDay: {"dia", "dias"},
	}
	u, ok := units[d.Unit]
	if d.Kind != DurationTimed || d.Amount < 1 || !ok {
		return ""
	}
	if d.Amount == 1 {
		return fmt.Sprintf("Fica por até 1 %s.", u[0])
	}
	return fmt.Sprintf("Fica por até %d %s.", d.Amount, u[1])
}

var (
	// longDurationRe reads a length of time as the SRD ("1 hour") or a trap of the master's ("1 hora") writes it.
	longDurationRe = regexp.MustCompile(`(?i)\b(\d+) *(minuto|minute|hora|hour|dia|day)s?\b`)
	// onlyACureRe reads an end that nothing but a cure brings, in the SRD's words or a trap's.
	onlyACureRe = regexp.MustCompile(`(?i)\buntil (?:the disease is cured|(?:it is )?cured|the curse is removed|freed by|magic)\b|\blasts until it is removed\b|\bser curad|\baté (?:ser )?(?:curad|removid)`)
)

// Outlasts says whether the text of a condition's end, a length of time or the words for it, lasts past any fight
// (RN-39): more than one minute, or until a cure. What ends with a hold, or has no end told, does not.
func Outlasts(text string) bool {
	if onlyACureRe.MatchString(text) {
		return true
	}
	m := longDurationRe.FindStringSubmatch(text)
	if m == nil {
		return false
	}
	n, err := strconv.Atoi(m[1])
	unit := strings.ToLower(m[2])
	return err == nil && (n > 1 || n == 1 && unit != "minuto" && unit != "minute")
}

// Outlasts says whether the condition of the failed save lasts past the fight.
func (s *ActionSave) Outlasts() bool { return s.UntilCured || Outlasts(s.Duration) }
