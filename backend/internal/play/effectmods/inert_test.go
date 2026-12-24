package effectmods

import (
	"encoding/json"
	"slices"
	"testing"
)

// A row that gives nothing is told with the conditions it kept when it landed; any other row with its own.
func TestTold(t *testing.T) {
	t.Parallel()
	inert, err := json.Marshal(Inert([]string{"condition:prone"}))
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	if got := Told(inert, nil); !slices.Equal(got, []string{"condition:prone"}) || !IsInert(inert) {
		t.Errorf("Told() of an inert row = %v, want prone", got)
	}
	if got := Told([]byte(`[]`), []string{"condition:blinded"}); !slices.Equal(got, []string{"condition:blinded"}) {
		t.Errorf("Told() of a row in force = %v, want its own", got)
	}
}
