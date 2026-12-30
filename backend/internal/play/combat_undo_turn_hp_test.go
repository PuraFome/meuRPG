package play

import (
	"slices"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/undotest"
)

// The master's "Desfazer" of a turn's end writes hit points, the temporary ones among them, only where the end changed
// them, and refuses when something changed them since.

// typedHP and typedTempHP write a number on a character's sheet with no event that would close the undo.
const (
	typedHP = `INSERT INTO character_vitals (character_id, hit_points_current, updated_at) VALUES ($1, $2, now())
		ON CONFLICT (character_id) DO UPDATE SET hit_points_current = $2`
	typedTempHP = `INSERT INTO character_vitals (character_id, hit_points_temporary, updated_at) VALUES ($1, $2, now())
		ON CONFLICT (character_id) DO UPDATE SET hit_points_temporary = $2`
)

func (a *armed) typed(t *testing.T, query string, c *charactersv1.Character, n int32) {
	t.Helper()
	a.execSQL(t, query, c.GetId(), n)
}

// theEndIsRefused asks for the undo of the last end and requires a refusal that names label and writes nothing.
func theEndIsRefused(t *testing.T, a *armed, e *playv1.Encounter, label string) {
	t.Helper()
	w := &undoWatch{a: a, names: undotest.NewNames()} // newUndoWatch corrects the sheets, which refuses the undo by itself
	before := w.picture(t)
	err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId())
	b := wantBlockedBy(t, "UndoLastAction(the end)", err, blockedUndoTargetChanged)
	if want := []string{a.id(t, label)}; !slices.Equal(b.GetCombatantIds(), want) {
		t.Errorf("combatant_ids = %v, want %v", b.GetCombatantIds(), want)
	}
	if d := difference(before, w.picture(t)); len(d) != 0 {
		t.Errorf("the refused undo wrote: %v", d)
	}
}

// frenzyEndsWithTheTurn is Brisa in a frenzy, with the level of exhaustion given, whose rage ends with her turn.
func frenzyEndsWithTheTurn(t *testing.T, level int32) (*armed, *playv1.Encounter) {
	t.Helper()
	a, e := berserkerTable(t, 3, "subclass:berserker")
	exhaust(t, a, e, "Brisa", level)
	e, err := a.rage(t, e, true)
	if err != nil {
		t.Fatalf("rage: %v", err)
	}
	return a, e
}

func TestUndoTurnEnd_HitPointsTheEndLeftAloneStay(t *testing.T) {
	t.Parallel()
	a, e := frenzyEndsWithTheTurn(t, 0)
	a.typed(t, typedHP, a.bri, 5)
	a.mustEndTurnRaw(t, e)
	if got := a.brisasExhaustion(t); got != 1 {
		t.Fatalf("exhaustion after the end = %d, want 1", got)
	}
	a.typed(t, typedHP, a.bri, 9) // healed
	if err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId()); err != nil {
		t.Fatalf("UndoLastAction(the end) error = %v", err)
	}
	if got := a.brisasExhaustion(t); got != 0 {
		t.Errorf("exhaustion after the undo = %d, want 0", got)
	}
	if got := a.vitals(t, a.bri).GetHitPointsCurrent(); got != 9 {
		t.Errorf("hit points = %d, want the heal to stay: 9", got)
	}
}

func TestUndoTurnEnd_ACreaturesHealAfterTheEndStays(t *testing.T) {
	t.Parallel()
	a, e := turnsFight(t)
	e = a.passTo(t, e, "Goblin")
	frenziedRow(t, a, e, "Goblin")
	const hp = `UPDATE combatants SET hp_current = $2 WHERE id = $1`
	a.execSQL(t, hp, a.id(t, "Goblin"), 2)
	a.mustEndTurnRaw(t, e)
	a.wantWritten(t, frenzyWritten)
	a.execSQL(t, hp, a.id(t, "Goblin"), 5) // healed
	if err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId()); err != nil {
		t.Fatalf("UndoLastAction(the end) error = %v", err)
	}
	if got, _, _ := a.hp(t, "Goblin"); got != 5 {
		t.Errorf("hit points = %d, want the heal to stay: 5", got)
	}
}

func TestUndoTurnEnd_IsRefusedWhenHitPointsChangedSinceTheEnd(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]func(t *testing.T){
		"a level that halved the maximum":   hitPointsChangedAfterTheCut,
		"temporary hit points the end took": tempChangedAfterTheEndTook,
		"temporary hit points the end gave": tempChangedAfterTheEndGave,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run(t)
		})
	}
}

func hitPointsChangedAfterTheCut(t *testing.T) {
	t.Helper()
	a, e := frenzyEndsWithTheTurn(t, 3)
	full := a.vitals(t, a.bri).GetHitPointsCurrent()
	a.mustEndTurnRaw(t, e)
	cut := a.vitals(t, a.bri).GetHitPointsCurrent()
	if cut >= full {
		t.Fatalf("hit points after the end = %d, want fewer than %d", cut, full)
	}
	a.typed(t, typedHP, a.bri, cut-4)
	theEndIsRefused(t, a, e, "Brisa")
}

func tempChangedAfterTheEndTook(t *testing.T) {
	t.Helper()
	a, e := turnsFight(t)
	heroismUntil(t, a, e, "Toren", "Pensantus", 1)
	a.typed(t, typedTempHP, a.toren, 20)
	a.mustEndTurnRaw(t, e)
	if got := a.vitals(t, a.toren).GetHitPointsTemporary(); got != 0 {
		t.Fatalf("temporary hit points after the end = %d, want 0", got)
	}
	a.typed(t, typedTempHP, a.toren, 7)
	theEndIsRefused(t, a, e, "Toren")
}

func tempChangedAfterTheEndGave(t *testing.T) {
	t.Helper()
	a, e := turnsFight(t)
	a.mustAddEffect(t, e, heroismSpell, []string{"Pensantus"}, withCaster(t, a, "Pensantus"))
	a.mustEndTurnRaw(t, e)
	given := a.vitals(t, a.pens).GetHitPointsTemporary()
	if given == 0 {
		t.Fatalf("the start of Pensantus's turn gave no temporary hit points")
	}
	a.typed(t, typedTempHP, a.pens, given+5)
	theEndIsRefused(t, a, e, "Pensantus")
}
