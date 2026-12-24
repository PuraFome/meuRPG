package play

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// RN-10: a hidden hostile beside a player's archer changes no entry, order or
// count of at_distance, and is an unnamed source of each entry that rolls.
func TestDistance_AHiddenHostileIsAnUnnamedSourceOfEachEntry(t *testing.T) {
	t.Parallel()
	read := func(t *testing.T, hidden bool) (*armed, *playv1.GetTurnOptionsResponse) {
		t.Helper()
		a, e := hiddenBeside(t)
		if hidden {
			a.mustBeside(t, e, "Toren", "Capitão Goblin")
		}
		opts := a.mustOptions(t, a.caio, e, "Toren")
		return a, opts
	}
	want := []string{"IN_REACH", "LONG", "BEYOND"}
	_, without := read(t, false)
	a, with := read(t, true)
	for what, opts := range map[string]*playv1.GetTurnOptionsResponse{"without it": without, "with it": with} {
		if got := distancesOf(targetOf(opts, longbowKey, "Goblin").GetAtDistance()); !slices.Equal(got, want) {
			t.Fatalf("at_distance %s = %v, want %v", what, got, want)
		}
	}
	tg := targetOf(with, longbowKey, "Goblin")
	wantAt(t, tg, farInReach, rolledDisadvantage, false, sourceOther)
	wantAt(t, tg, farLong, rolledDisadvantage, false, sourceLong) // already at disadvantage: the hidden one changes nothing, so no line
	wantAt(t, tg, farBeyond, rolledNormal, false)
	for _, at := range tg.GetAtDistance() {
		for _, s := range at.GetSources() {
			if s.GetKind() == sourceOther && !strings.Contains(s.GetTextPt(), "Outra fonte") {
				t.Errorf("%s: the source reads %q, want \"Outra fonte\"", distanceName(at.GetDistance()), s.GetTextPt())
			}
		}
	}
	if js := protojson.Format(with); strings.Contains(js, "Capitão") || strings.Contains(js, a.id(t, "Capitão Goblin")) {
		t.Error("a player reads the options with the hidden creature in them")
	}
}
