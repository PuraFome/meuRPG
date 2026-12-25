package copies

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The numbers of the copies the players read have no gap made by a copy they have never read. A copy read once keeps its
// label for good, and no two copies have one label.

// Copy is a combatant as the numbering reads it. Unread is the name, without a number, of a copy no player has read yet;
// nil once it was shown.
type Copy struct {
	ID     string
	Label  string
	Unread *string
	Hidden bool
}

// Change is what Plan changes in one copy: how it was and how it is.
type Change struct{ Was, Now Copy }

// Record is one change as its event keeps it, for the undo: numbers and never a name, 0 for the plain name. Unread says
// the copy had not been read before the change.
type Record struct {
	ID     string `json:"id"`
	Old    uint64 `json:"old,omitempty"`
	New    uint64 `json:"new,omitempty"`
	Unread bool   `json:"unread,omitempty"`
}

// Record is what the event keeps of the change. Plan changes unread copies alone.
func (ch Change) Record() Record {
	base := *ch.Was.Unread
	return Record{ID: ch.Was.ID, Old: suffix(ch.Was.Label, base), New: suffix(ch.Now.Label, base), Unread: true}
}

// Back gives the copies to write to undo the records, the last change first. The base name of a copy is the one it keeps
// while unread, else its label without the new number. A copy that is read and in sight keeps its label, and one that left
// the combat is left alone.
func Back(rows []Copy, records []Record) []Copy {
	at := make(map[string]Copy, len(rows))
	for _, r := range rows {
		at[r.ID] = r
	}
	var out []Copy
	for _, rec := range slices.Backward(records) {
		now, ok := at[rec.ID]
		if !ok || now.Unread == nil && !now.Hidden {
			continue
		}
		base := baseOf(now, rec.New)
		was := Copy{ID: rec.ID, Label: base, Hidden: now.Hidden}
		if rec.Old != 0 {
			was.Label += " " + strconv.FormatUint(rec.Old, 10)
		}
		if rec.Unread {
			was.Unread = &base
		}
		at[rec.ID] = was
		out = append(out, was)
	}
	return out
}

func baseOf(c Copy, n uint64) string {
	switch {
	case c.Unread != nil:
		return *c.Unread
	case n == 0:
		return c.Label
	}
	return strings.TrimSuffix(c.Label, " "+strconv.FormatUint(n, 10))
}

// suffix is the number written in a copy's label, 0 for the plain name.
func suffix(label, base string) uint64 {
	if label == base {
		return 0
	}
	return number(label, base)
}

// Base is the name the labels of name are numbered on: a long name is cut to leave room for the number.
func Base(name string) string {
	if utf8.RuneCountInString(name) > MaxLabel-4 {
		return string([]rune(name)[:MaxLabel-4])
	}
	return name
}

// Unread is what a copy of name keeps when it comes in: its base name when hidden, nil when shown.
func Unread(name string, hidden bool) *string {
	if !hidden {
		return nil
	}
	return new(Base(name))
}

// Join gives the labels of count copies that come into the combat of rows: shown ones are numbered after the labels read,
// hidden ones after all of them.
func Join(name string, count int, hidden bool, rows []Copy) []string {
	taken := make(map[string]bool, len(rows))
	for _, r := range rows {
		if hidden || r.Unread == nil {
			taken[r.Label] = true
		}
	}
	return Labels(name, count, taken)
}

// Plan says what changes once copies were shown, or came in shown. The unread copies that are not hidden now keep their
// labels when, with the ones read, no lower number of their name is missing; else they are numbered after the ones read,
// in the order of their numbers. Then an unread hidden copy whose label is taken, by a copy read or by another unread
// one before it, moves to the lowest number free.
func Plan(rows []Copy) []Change {
	read := map[string]bool{}
	var names []string
	shown := map[string][]Copy{}
	for _, r := range rows {
		switch {
		case r.Unread == nil:
			read[r.Label] = true
		case !r.Hidden:
			if shown[*r.Unread] == nil {
				names = append(names, *r.Unread)
			}
			shown[*r.Unread] = append(shown[*r.Unread], r)
		}
	}
	var out []Change
	for _, name := range names {
		out = append(out, show(name, shown[name], read)...)
	}
	return append(out, move(rows, read)...)
}

// show reads the copies of one name shown together, adding their labels to read.
func show(name string, group []Copy, read map[string]bool) []Change {
	slices.SortStableFunc(group, func(a, b Copy) int { return cmp.Compare(number(a.Label, name), number(b.Label, name)) })
	keep := gapless(name, group, read)
	var labels []string
	if keep {
		for _, c := range group {
			read[c.Label] = true
		}
	} else {
		labels = Labels(name, len(group), read)
	}
	out := make([]Change, len(group))
	for i, c := range group {
		now := Copy{ID: c.ID, Label: c.Label}
		if !keep {
			now.Label = labels[i]
		}
		out[i] = Change{Was: c, Now: now}
	}
	return out
}

// gapless says whether the group can keep its labels: none is taken, by label or by number, and every number of name up
// to the group's highest is one of a copy read or of the group.
func gapless(name string, group []Copy, read map[string]bool) bool {
	there := map[uint64]bool{}
	for label := range read {
		if label == name || numberedCopy(label, name) {
			there[number(label, name)] = true
		}
	}
	highest := uint64(0)
	for _, c := range group {
		n := number(c.Label, name)
		if read[c.Label] || there[n] {
			return false
		}
		there[n], highest = true, max(highest, n)
	}
	for n := uint64(1); n <= highest; n++ {
		if !there[n] {
			return false
		}
	}
	return true
}

// number is the number of a copy's label: the plain name counts as 1.
func number(label, name string) uint64 {
	n, err := strconv.ParseUint(strings.TrimPrefix(label, name+" "), 10, 32)
	if err != nil {
		return 1
	}
	return n
}

// move numbers again the unread hidden copies whose label a copy read has, or an unread one before them.
func move(rows []Copy, read map[string]bool) []Change {
	hidden := func(c Copy) bool { return c.Hidden && c.Unread != nil }
	taken := maps.Clone(read)
	for _, r := range rows {
		if hidden(r) {
			taken[r.Label] = true
		}
	}
	held := maps.Clone(read)
	var out []Change
	for _, r := range rows {
		if !hidden(r) {
			continue
		}
		now := r
		if held[r.Label] {
			now.Label = Labels(*r.Unread, 1, taken)[0]
			out = append(out, Change{Was: r, Now: now})
		}
		held[now.Label] = true
	}
	return out
}
