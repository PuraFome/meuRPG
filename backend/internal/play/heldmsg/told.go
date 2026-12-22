package heldmsg

import "slices"

// Untold adds to told the master ("") and the users that are not in it yet, and returns those it added: one change tells each of them
// once, however many held rolls of theirs it writes.
func Untold(told *[]string, users []string) []string {
	before := len(*told)
	for _, to := range append([]string{""}, users...) {
		if !slices.Contains(*told, to) {
			*told = append(*told, to)
		}
	}
	return (*told)[before:]
}
