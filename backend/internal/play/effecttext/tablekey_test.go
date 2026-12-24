package effecttext

import "testing"

// A key of the table's content ends in "@mesa", with or without a "#..." of its own after it.
func TestIsTableKey(t *testing.T) {
	t.Parallel()
	for key, want := range map[string]bool{
		"feature:x@mesa": true, "feature:x@mesa#2": true, "feature:x@mesa#hit1": true,
		"spell:bless": false, "feature:x#2": false, "spell:mesa": false, "x@mesada": false,
	} {
		if got := isTableKey(key); got != want {
			t.Errorf("isTableKey(%q) = %v, want %v", key, got, want)
		}
	}
}
