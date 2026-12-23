package leaktest

import (
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/space"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// squeeze makes the combatant Large on its square and has its row say it holds only the west squares of its space.
func (w *world) squeeze(t *testing.T, id string, col, row int, veiled bool) {
	t.Helper()
	held := grid.SpaceOf(grid.Square{Col: col, Row: row}, grid.SizeLarge).WithOff(0b1010)
	if _, err := w.pool.Exec(t.Context(), `UPDATE combatants SET size = 'large', grid_col = $2, grid_row = $3, space_off = $4 WHERE id = $1`,
		id, col, row, space.Pack(held, veiled)); err != nil {
		t.Fatalf("squeeze the combatant: %v", err)
	}
}

// squeezeRead is what p reads of the combatant.
func (w *world) squeezeRead(t *testing.T, p *person, id string) string {
	t.Helper()
	res := must(p.combat.GetEncounter(t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: w.campaign})))
	for _, c := range res.GetEncounter().GetCombatants() {
		if c.GetId() == id {
			return jsonOf(c)
		}
	}
	return ""
}

var squeezeWords = []string{`"squeezed"`, "squeezedSquares", "Espremido"}

// Who sees a squeezing creature reads it; who does not see it reads nothing of it.
func TestSqueezeIsToldToWhoSeesTheCreature(t *testing.T) {
	w := newWorld(t)
	seen, hidden, own := w.combatant(w.seenNPC), w.combatant(w.hiddenNPC), w.combatant(w.pens)
	w.squeeze(t, seen.GetId(), 9, 7, false)
	w.squeeze(t, hidden.GetId(), 14, 7, false)
	w.squeeze(t, own.GetId(), 5, 5, false)
	for _, p := range []*person{w.master, w.ana, w.caio} {
		for _, id := range []string{seen.GetId(), own.GetId()} {
			got := w.squeezeRead(t, p, id)
			for _, needle := range squeezeWords {
				if !strings.Contains(got, needle) {
					t.Errorf("%s reads no %q of a squeezing creature it sees: %s", p.name, needle, got)
				}
			}
		}
	}
	if got := w.squeezeRead(t, w.master, hidden.GetId()); !strings.Contains(got, "Espremido") {
		t.Fatalf("the positive control failed: the master reads no Espremido of the hidden creature: %s", got)
	}
	for _, p := range []*person{w.ana, w.caio} {
		if got := w.squeezeRead(t, p, hidden.GetId()); got != "" {
			t.Errorf("%s reads the hidden creature: %s", p.name, got)
		}
	}
	tv := w.tvReader()
	screen := w.readScreen(t, "squeeze", tv, nil)
	w.chooseScreen(t, screen.GetChoiceRevision(), false, playv1.TableScreenKind_TABLE_SCREEN_KIND_COMBAT)
	got := protojsonText(w.readScreen(t, "squeeze, the combat", tv, nil))
	if strings.Contains(got, hidden.GetId()) {
		t.Errorf("the TV reads the hidden creature: %s", got)
	}
}

// A visible rider of a hidden mount tells nothing of the mount's squeeze; after the reveal it does (the positive control).
func TestSqueezeOfAHiddenMountIsNotToldByItsRider(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	e := w.encounter
	mount, rider := w.combatant(w.hiddenNPC), w.combatant(w.seenNPC)
	ride := func(veiled bool) {
		w.squeeze(t, mount.GetId(), 14, 7, false)
		w.squeeze(t, rider.GetId(), 14, 7, veiled)
		if _, err := w.pool.Exec(ctx, `UPDATE combatants SET size = 'medium', mounted_on_id = $1 WHERE id = $2`, mount.GetId(), rider.GetId()); err != nil {
			t.Fatalf("put the rider on the mount: %v", err)
		}
	}
	ride(true)
	if got := w.squeezeRead(t, w.master, rider.GetId()); !strings.Contains(got, "Espremido") {
		t.Fatalf("the positive control failed: the master reads no Espremido of the rider: %s", got)
	}
	for _, p := range []*person{w.ana, w.caio} {
		got := w.squeezeRead(t, p, rider.GetId())
		for _, needle := range squeezeWords {
			if strings.Contains(got, needle) {
				t.Errorf("%s reads %q of the rider of a hidden mount: %s", p.name, needle, got)
			}
		}
	}
	must(w.master.combat.SetCombatantHidden(ctx, rq(&playv1.SetCombatantHiddenRequest{CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: mount.GetId(), IdempotencyKey: newKey(), Hidden: false})))
	ride(false)
	if got := w.squeezeRead(t, w.ana, rider.GetId()); !strings.Contains(got, "Espremido") {
		t.Errorf("Ana reads no Espremido of the rider once the mount is revealed: %s", got)
	}
}
