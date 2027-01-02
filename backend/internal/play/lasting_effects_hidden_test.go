package play

import (
	"os"
	"regexp"
	"slices"
	"testing"
)

// The conditions only their creature's player and the master read (they have no outward sign)
// are the ones the content file says are owner-class.
func TestTheOwnerOnlyConditionsAreTheOnesTheContentSays(t *testing.T) {
	t.Parallel()
	c, err := testRules()
	if err != nil {
		t.Fatalf("rules.LoadSRD() error = %v", err)
	}
	var owner []string
	for _, k := range c.ConditionKeys() {
		if info, ok := c.ConditionInfo(k); ok && info.Visibility == "owner" {
			owner = append(owner, k)
		}
	}
	slices.Sort(owner)
	want := slices.Clone(ownerOnlyConditions)
	slices.Sort(want)
	if !slices.Equal(owner, want) {
		t.Errorf("owner-class conditions in the content = %v, in the service = %v", owner, want)
	}
	// The web keeps its own copy of the list (the conditions dialog marks them). Read here too, so that a change of
	// this side alone fails where the Go tests run.
	src, err := os.ReadFile("../../../web/src/app/core/combat/conditions.ts")
	if err != nil {
		t.Fatalf("read the web's conditions: %v", err)
	}
	list := regexp.MustCompile(`OWNER_ONLY_CONDITIONS: readonly string\[\] = \[([^\]]*)\]`).FindSubmatch(src)
	if list == nil {
		t.Fatal("OWNER_ONLY_CONDITIONS is not in the web's conditions.ts")
	}
	var web []string
	for _, k := range regexp.MustCompile(`'([^']+)'`).FindAllSubmatch(list[1], -1) {
		web = append(web, string(k[1]))
	}
	slices.Sort(web)
	if !slices.Equal(web, want) {
		t.Errorf("owner-class conditions in the web = %v, in the service = %v", web, want)
	}
}
