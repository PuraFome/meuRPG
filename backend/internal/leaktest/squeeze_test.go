package leaktest

import (
	"slices"
	"strings"
	"testing"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// large makes the combatant Large on the square, so that walls painted beside it squeeze it.
func (w *world) large(t *testing.T, id string, col, row int32) {
	t.Helper()
	if _, err := w.pool.Exec(t.Context(), `UPDATE combatants SET size = 'large', grid_col = $2, grid_row = $3 WHERE id = $1`, id, col, row); err != nil {
		t.Fatalf("make the combatant Large: %v", err)
	}
}

// squeeze paints a wall on the two squares east of each square, under the east half of a Large creature there, and then
// changes the combat, which is when the spaces are worked out.
func (w *world) squeeze(t *testing.T, squares ...[2]int32) {
	t.Helper()
	var walls [][2]int32
	for _, sq := range squares {
		walls = append(walls, [2]int32{sq[0] + 1, sq[1]}, [2]int32{sq[0] + 1, sq[1] + 1})
	}
	w.paint(w.fogMap, mapsv1.MapLayer_MAP_LAYER_WALL, 1, walls)
	w.placeForced(w.master, w.encounter.GetId(), placement{w.combatant(w.toren).GetId(), 3, 12})
}

// listedRead is what p reads of the combatant, and whether it is listed at all.
func (w *world) listedRead(t *testing.T, p *person, id string) (string, bool) {
	t.Helper()
	res := must(p.combat.GetEncounter(t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: w.campaign})))
	for _, c := range res.GetEncounter().GetCombatants() {
		if c.GetId() == id {
			return jsonOf(c), true
		}
	}
	return "", false
}

// squeezeRead is listedRead of a combatant p must read: a missing one would pass any "reads nothing" check.
func (w *world) squeezeRead(t *testing.T, p *person, id string) string {
	t.Helper()
	got, ok := w.listedRead(t, p, id)
	if !ok {
		t.Fatalf("%s does not read the combatant %s at all", p.name, id)
	}
	return got
}

var squeezeWords = []string{`"squeezed"`, "squeezedSquares", "SQUEEZED", "Espremido"}

// Who sees a squeezing creature reads it; who does not see it reads nothing of it.
func TestSqueezeIsToldToWhoSeesTheCreature(t *testing.T) {
	w := newWorld(t)
	seen, hidden, own := w.combatant(w.seenNPC), w.combatant(w.hiddenNPC), w.combatant(w.pens)
	w.large(t, seen.GetId(), 9, 7)
	w.large(t, hidden.GetId(), 14, 7)
	w.large(t, own.GetId(), 5, 5)
	w.squeeze(t, [2]int32{9, 7}, [2]int32{14, 7}, [2]int32{5, 5})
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
		if got, ok := w.listedRead(t, p, hidden.GetId()); ok {
			t.Errorf("%s reads the hidden creature: %s", p.name, got)
		}
	}
	w.checkScreenOfSqueeze(t, seen, hidden)
}

// checkScreenOfSqueeze holds the screen of the table to carry the combat and nothing of the hidden creature.
func (w *world) checkScreenOfSqueeze(t *testing.T, seen, hidden *playv1.Combatant) {
	t.Helper()
	tv := w.tvReader()
	screen := w.readScreen(t, "squeeze", tv, nil)
	w.chooseScreen(t, screen.GetChoiceRevision(), false, playv1.TableScreenKind_TABLE_SCREEN_KIND_COMBAT)
	got := protojsonText(w.readScreen(t, "squeeze, the combat", tv, nil))
	if !strings.Contains(got, seen.GetLabel()) {
		t.Fatalf("the positive control failed: the TV reads nothing of the combat: %s", got)
	}
	if strings.Contains(got, hidden.GetId()) || strings.Contains(got, hidden.GetLabel()) {
		t.Errorf("the TV reads the hidden creature: %s", got)
	}
}

// A visible rider of a hidden mount tells nothing of the mount's squeeze; after the reveal it does (the positive control).
func TestSqueezeOfAHiddenMountIsNotToldByItsRider(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	e := w.encounter
	mount, rider := w.combatant(w.hiddenNPC), w.combatant(w.seenNPC)
	w.large(t, mount.GetId(), 14, 7)
	if _, err := w.pool.Exec(ctx, `UPDATE combatants SET size = 'medium', mounted_on_id = $1, grid_col = 14, grid_row = 7 WHERE id = $2`, mount.GetId(), rider.GetId()); err != nil {
		t.Fatalf("put the rider on the mount: %v", err)
	}
	w.squeeze(t, [2]int32{14, 7})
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
	if got := w.squeezeRead(t, w.ana, rider.GetId()); !strings.Contains(got, "Espremido") {
		t.Errorf("Ana reads no Espremido of the rider once the mount is revealed: %s", got)
	}
}

// noSqueeze fails when what p reads says anything of a squeeze.
func noSqueeze(t *testing.T, p *person, what, got string) {
	t.Helper()
	for _, needle := range squeezeWords {
		if strings.Contains(got, needle) {
			t.Errorf("%s reads %q in %s: %s", p.name, needle, what, got)
		}
	}
}

// Caio's rider on a hidden mount, a wall painted under the mount and then a change of the combat: the rider's card, the
// list of targets, the attack's line, the screen of the table and the save a push asks tell nothing of the squeeze to a
// player. The rider's own sources read as those of any hidden source.
func TestSqueezeOfAHiddenMountReadsAsAnyHiddenSource(t *testing.T) {
	w, rider, mount := pairWorld(t, "mount")
	ctx := t.Context()
	w.paint(w.fogMap, mapsv1.MapLayer_MAP_LAYER_WALL, 1, [][2]int32{{12, 7}, {12, 8}})
	w.placeForced(w.master, w.encounter.GetId(), placement{w.combatant(w.pens).GetId(), 13, 9})
	if got := w.squeezeRead(t, w.master, rider.GetId()); !strings.Contains(got, "Espremido") {
		t.Fatalf("the positive control failed: the master reads no Espremido of the rider: %s", got)
	}
	players := []*person{w.ana, w.caio}
	for _, p := range players {
		noSqueeze(t, p, "the rider's card", w.squeezeRead(t, p, rider.GetId()))
	}

	w.toTurnOf(w.toren.GetId())
	options := func(p *person) *playv1.GetTurnOptionsResponse {
		return must(p.combat.GetTurnOptions(ctx, rq(&playv1.GetTurnOptionsRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: rider.GetId()})))
	}
	if got := jsonOf(options(w.master)); !strings.Contains(got, "Espremido: desvantagem nos ataques") {
		t.Fatalf("the positive control failed: the master's targets have no Espremido: %s", got)
	}
	mine := options(w.caio)
	noSqueeze(t, w.caio, "the targets", jsonOf(mine))
	if got := jsonOf(mine); !strings.Contains(got, "Outra fonte: desvantagem") {
		t.Errorf("Caio reads no hidden source on his rider's targets: %s", got)
	}

	attacked := false
	pensID := w.combatant(w.pens).GetId()
	for _, g := range mine.GetAttackTargets() {
		if attacked || !slices.ContainsFunc(g.GetTargets(), func(tg *playv1.TargetInReach) bool { return tg.GetCombatantId() == pensID }) {
			continue
		}
		res := must(w.caio.combat.RollAttack(ctx, rq(&playv1.RollAttackRequest{
			CampaignId: w.campaign, EncounterId: w.encounter.GetId(), AttackerId: rider.GetId(), AttackKey: g.GetAttackKey(), TargetId: pensID,
			IdempotencyKey: newKey(), Roll: &playv1.RollAttackRequest_RollInApp{RollInApp: true},
		})))
		noSqueeze(t, w.caio, "the answer of the attack", jsonOf(res))
		attacked = true
	}
	if !attacked {
		t.Fatal("the rider has no attack that reaches Pensantus")
	}
	copies := w.copies(w.encounter.GetId())
	if !strings.Contains(copies[w.caio.name], "COMBAT_LOG_KIND_ATTACK") {
		t.Fatalf("the positive control failed: Caio's log has no line of the attack: %s", copies[w.caio.name])
	}
	for _, p := range players {
		noSqueeze(t, p, "the log and the encounter", copies[p.name])
	}

	tv := w.tvReader()
	screen := w.readScreen(t, "squeeze", tv, nil)
	w.chooseScreen(t, screen.GetChoiceRevision(), false, playv1.TableScreenKind_TABLE_SCREEN_KIND_COMBAT)
	got := protojsonText(w.readScreen(t, "squeeze, the combat", tv, nil))
	if !strings.Contains(got, w.combatant(w.pens).GetLabel()) {
		t.Fatalf("the positive control failed: the TV reads nothing of the combat: %s", got)
	}
	noSqueeze(t, tv, "the screen", got)

	w.shovePushes(mount)
	asked := w.copies(w.encounter.GetId())
	if w.encounterOf(w.master).GetMountSave().GetRiderId() != rider.GetId() {
		t.Fatalf("the positive control failed: the push asked no save of the rider")
	}
	for _, p := range players {
		noSqueeze(t, p, "the save asked", asked[p.name])
	}
}

// A creature squeezing where the fog hides it from a player is not listed to them, and so reads of nothing of it.
func TestSqueezeUnseenInTheFogIsNotTold(t *testing.T) {
	rt := newRollsTableFog(t, true, nil)
	id := rt.ids["EscondidoB"]
	must(rt.master.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: id, IdempotencyKey: newKey(), Hidden: false})))
	if _, err := rt.pool.Exec(t.Context(), `UPDATE combatants SET size = 'large' WHERE id = $1`, id); err != nil {
		t.Fatalf("make the creature Large: %v", err)
	}
	rt.placeForced(rt.master, rt.encounter.GetId(), placement{id, 16, 9})
	rt.paint(rt.fogMap, mapsv1.MapLayer_MAP_LAYER_WALL, 1, [][2]int32{{17, 9}, {17, 10}})
	rt.placeForced(rt.master, rt.encounter.GetId(), placement{rt.ids["Arbusto"], 3, 3})
	if got := rt.squeezeRead(t, rt.master, id); !strings.Contains(got, "Espremido") {
		t.Fatalf("the positive control failed: the master reads no Espremido east of the wall: %s", got)
	}
	for _, p := range []*person{rt.ana, rt.caio} {
		if got, ok := rt.listedRead(t, p, id); ok {
			t.Errorf("%s reads the creature the fog hides: %s", p.name, got)
		}
		noSqueeze(t, p, "the log", jsonOf(rt.logOf(p)))
	}
}
