package effectmods

import (
	"encoding/json"
	"testing"
)

func TestInert(t *testing.T) {
	t.Parallel()
	body, err := json.Marshal(Inert())
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	if !IsInert(body) || IsInert([]byte(`[]`)) || IsInert([]byte(`[{"kind":"speed_add"}]`)) {
		t.Errorf("IsInert: the marker alone marks a row, got body %s", body)
	}
	if got := InForce(Inert()); len(got) != 0 {
		t.Errorf("InForce() = %v, want none", got)
	}
}
