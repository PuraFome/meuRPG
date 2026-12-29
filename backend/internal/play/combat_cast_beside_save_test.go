package play

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// PM-04, #1927: while the only open questions are the saves that one cast's damage asked, the same cast's damage
// goes in on the other targets. These tests need the database (MEURPG_TEST_DATABASE_URL).

// castBesideFight puts the three heroes in the blast around (20, 7); the goblins and the captain stand out of it.
func castBesideFight(t *testing.T, level int32, spell string) (*cave, *playv1.Encounter) {
	t.Helper()
	c := newCaveWith(t, level, []string{spell})
	e := c.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: c.goblins.GetId(), Count: 3}, {CharacterId: c.capitao.GetId()}},
		npcRolls: []int{2, 2, 2, 2},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		reveal:   []string{"Goblin 1", "Goblin 2", "Goblin 3", "Capitão Goblin"},
		at: map[string][2]int32{
			"Pensantus": {20, 8}, "Toren": {21, 8}, "Brisa": {21, 7},
			"Goblin 1": {18, 7}, "Goblin 2": {22, 8}, "Goblin 3": {20, 3}, "Capitão Goblin": {12, 13},
		},
	})
	e = c.passTo(t, e, "Pensantus")
	return c, e
}

// castAndRoll casts the spell and rolls every damage of it with dice that all show 1; it answers the pending
// damages of each label.
func (c *cave) castAndRoll(t *testing.T, e *playv1.Encounter, spell string, slot int32, labels ...string) map[string][]string {
	t.Helper()
	c.h.roller.queue(slices.Repeat([]int{1}, 6)...)
	cast := c.mustCastArea(t, c.ana, "Pensantus", spell, slotOfLevel(slot), at(20, 7), nil)
	out := map[string][]string{}
	rolled := map[string]bool{}
	for _, label := range labels {
		id := c.id(t, label)
		for _, p := range cast.GetCast().GetPendingDamages() {
			if p.GetTargetId() != id {
				continue
			}
			if !rolled[p.GetDamageTypePt()] { // one roll settles the type for the whole cast
				c.h.roller.queue(slices.Repeat([]int{1}, 8)...)
				c.mustDamage(t, c.ana, e, p.GetId(), inAppDamage)
				rolled[p.GetDamageTypePt()] = true
			}
			out[label] = append(out[label], p.GetId())
		}
		if len(out[label]) == 0 {
			t.Fatalf("no pending damage for %s in %v", label, cast.GetCast().GetPendingDamages())
		}
	}
	return out
}

func (c *cave) mustApply(t *testing.T, e *playv1.Encounter, id string) {
	t.Helper()
	p, err := c.settle(t, c.master, e, id, true)
	if err != nil || p.GetStatus() != playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_APPLIED {
		t.Fatalf("ApplyPendingDamage() = %v, %v; want it applied", p, err)
	}
}

func (c *cave) wantApplyHeld(t *testing.T, e *playv1.Encounter, what, id string, reason playv1.EncounterBlockedReason) {
	t.Helper()
	_, err := c.settle(t, c.master, e, id, true)
	wantBlockedBy(t, what, err, reason)
}

func TestACastsDamageGoesInBesideTheSaveAnotherTargetOwes(t *testing.T) {
	t.Parallel()
	const save = playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_CONCENTRATION_SAVE_PENDING
	for _, tc := range []struct {
		name, key, caster string
		on                []string
		kind              playv1.ReactionKind
		reason            playv1.EncounterBlockedReason
	}{
		{"concentration", "spell:bless", "Toren", []string{"Brisa"}, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE, save},
		{"effect save", "spell:hideous-laughter", "Capitão Goblin", []string{"Toren"}, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_REACTION_PENDING},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, e := castBesideFight(t, 5, fireball)
			c.mustAddEffect(t, e, tc.key, tc.on, withCaster(t, c.armed, tc.caster))
			p := c.castAndRoll(t, e, fireball, 3, "Toren", "Brisa", "Pensantus")
			c.mustApply(t, e, p["Toren"][0])
			if c.windowOf(t, c.master, tc.kind) == nil {
				t.Fatalf("the master's windows = %v, want the save the damage asks", c.windows(t, c.master))
			}
			c.wantOtherCastsHeld(t, e, p["Brisa"][0], tc.reason)

			c.wantUndoBesideTheSave(t, e, p["Brisa"][0], tc.kind)
			before := c.vitals(t, c.bri).GetHitPointsCurrent()
			c.mustApply(t, e, p["Brisa"][0])
			if got := c.vitals(t, c.bri).GetHitPointsCurrent(); got >= before {
				t.Errorf("Brisa has %d hit points, had %d; want the damage in", got, before)
			}
			if tc.caster == "Toren" && cardOf(t, byLabel(t, c.get(t, c.master), "Brisa"), tc.key) == nil {
				t.Error("what the held spell gives Brisa is gone while the save waits")
			}
			c.mustApply(t, e, p["Pensantus"][0])
			// The rest of the turn still waits.
			if _, err := c.endTurn(t, c.ana, e, false); err == nil {
				t.Error("EndTurn went through while the save waits")
			}
		})
	}
}

// wantUndoBesideTheSave applies the damage and undoes it with the save still open: nothing differs.
func (c *cave) wantUndoBesideTheSave(t *testing.T, e *playv1.Encounter, id string, kind playv1.ReactionKind) {
	t.Helper()
	w := newUndoWatch(t, c.armed)
	w.run(t, "a damage applied beside an open save", nil, func() { c.mustApply(t, e, id) })
	if c.windowOf(t, c.master, kind) == nil {
		t.Fatalf("the save closed with the undo of another target's damage")
	}
}

// wantOtherCastsHeld checks that the damage waits when it is another cast's, or of no cast, and leaves it as it was.
func (c *cave) wantOtherCastsHeld(t *testing.T, e *playv1.Encounter, id string, reason playv1.EncounterBlockedReason) {
	t.Helper()
	var castID string
	if err := c.h.pool.QueryRow(t.Context(), `SELECT cast_id::TEXT FROM pending_damages WHERE id = $1`, id).Scan(&castID); err != nil {
		t.Fatalf("read the cast id: %v", err)
	}
	c.execSQL(t, `UPDATE pending_damages SET cast_id = $2 WHERE id = $1`, id, uuid.New().String())
	c.wantApplyHeld(t, e, "another cast's damage", id, reason)
	c.execSQL(t, `UPDATE pending_damages SET cast_id = NULL WHERE id = $1`, id)
	c.wantApplyHeld(t, e, "a damage of no cast", id, reason)
	c.execSQL(t, `UPDATE pending_damages SET cast_id = $2 WHERE id = $1`, id, castID)
}

// A spell of two damage types hits everybody with both at once. An effect's save opens with the first type, so the others'
// second type goes in and the second type of who owes the save waits. The concentration save opens only after both types
// went in on the one who concentrates (castConcentrationDC), so nothing of that creature is left to wait.
func TestTheSecondDamageTypeOfACastGoesInForTheOthers(t *testing.T) {
	t.Parallel()
	const iceStorm = "spell:ice-storm"
	cast := func(t *testing.T, key, caster, on string) (*cave, *playv1.Encounter, map[string][]string) {
		t.Helper()
		c, e := castBesideFight(t, 7, iceStorm)
		c.mustAddEffect(t, e, key, []string{on}, withCaster(t, c.armed, caster))
		p := c.castAndRoll(t, e, iceStorm, 4, "Toren", "Brisa", "Pensantus")
		for label, ids := range p {
			if len(ids) != 2 {
				t.Fatalf("%s has %d pending damages, want one of each type", label, len(ids))
			}
		}
		c.mustApply(t, e, p["Toren"][0])
		return c, e, p
	}
	t.Run("effect save", func(t *testing.T) {
		t.Parallel()
		c, e, p := cast(t, "spell:hideous-laughter", "Capitão Goblin", "Toren")
		if c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) == nil {
			t.Fatalf("the master's windows = %v, want the save the first type asks", c.windows(t, c.master))
		}
		for _, id := range slices.Concat(p["Brisa"], p["Pensantus"]) {
			c.mustApply(t, e, id)
		}
		c.wantApplyHeld(t, e, "the second type on who owes the save", p["Toren"][1],
			playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_REACTION_PENDING)
	})
	t.Run("concentration", func(t *testing.T) {
		t.Parallel()
		c, e, p := cast(t, "spell:bless", "Toren", "Brisa")
		if w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE); w != nil {
			t.Fatalf("a concentration save opened after the first type: %v", w)
		}
		for _, id := range slices.Concat(p["Brisa"], p["Pensantus"], p["Toren"][1:]) {
			c.mustApply(t, e, id)
		}
		if w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE); w.GetReactorId() != c.id(t, "Toren") {
			t.Errorf("the master's windows = %v, want Toren's save after both types", c.windows(t, c.master))
		}
	})
}

// What the held spell gives still counts for the others: a table spell that Toren concentrates on gives Brisa
// resistance to fire, and her damage goes in at half while his save waits.
func TestTheHeldSpellsResistanceCountsForTheOthers(t *testing.T) {
	t.Parallel()
	c, e := castBesideFight(t, 5, fireball)
	mark := tableSpell("Marca de Nanquim", 1, "class:wizard", rulesv1.SpellRangeKind_SPELL_RANGE_KIND_RANGED, tableTarget(rulesv1.TableSpellTargetKind_TABLE_SPELL_TARGET_KIND_CREATURE))
	mark.Concentration = true
	mark.Duration = &rulesv1.TableSpellDuration{Kind: rulesv1.SpellDurationKind_SPELL_DURATION_KIND_TIMED, Amount: 1, Unit: rulesv1.SpellDurationUnit_SPELL_DURATION_UNIT_MINUTE, UpTo: true}
	mark.Effect = &rulesv1.TableSpellEffect{Visibility: rulesv1.TableEffectAudience_TABLE_EFFECT_AUDIENCE_PUBLIC, Modifiers: []*tableMod{{
		Kind: rulesv1.TableEffectModifierKind_TABLE_EFFECT_MODIFIER_KIND_RESISTANCE, ResistanceKind: rulesv1.TableResistanceKind_TABLE_RESISTANCE_KIND_RESIST,
		DamageTypes: []string{"damage-type:fire"},
	}}}
	if _, err := c.master.table.CreateTableEntry(t.Context(), connect.NewRequest(&rulesv1.CreateTableEntryRequest{
		CampaignId: c.campaignID, Body: &rulesv1.CreateTableEntryRequest_TableSpell{TableSpell: mark},
	})); err != nil {
		t.Fatalf("CreateTableEntry() error = %v", err)
	}
	c.mustAddEffect(t, e, tableMark, []string{"Brisa"}, withCaster(t, c.armed, "Toren"))
	p := c.castAndRoll(t, e, fireball, 3, "Toren", "Brisa", "Pensantus")
	c.mustApply(t, e, p["Toren"][0])
	if c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE) == nil {
		t.Fatalf("the master's windows = %v, want Toren's save", c.windows(t, c.master))
	}
	bri, pens := c.vitals(t, c.bri).GetHitPointsCurrent(), c.vitals(t, c.pens).GetHitPointsCurrent()
	c.mustApply(t, e, p["Brisa"][0])
	c.mustApply(t, e, p["Pensantus"][0])
	bri, pens = bri-c.vitals(t, c.bri).GetHitPointsCurrent(), pens-c.vitals(t, c.pens).GetHitPointsCurrent()
	if pens != 8 || bri != 4 {
		t.Errorf("Pensantus took %d and Brisa %d, want 8 and the half of it", pens, bri)
	}
}

// Two of the cast's damages applied at once beside the open save both go in.
func TestTwoDamagesOfACastApplyAtOnceBesideASave(t *testing.T) {
	t.Parallel()
	c, e := castBesideFight(t, 5, fireball)
	c.mustAddEffect(t, e, "spell:bless", []string{"Brisa"}, withCaster(t, c.armed, "Toren"))
	p := c.castAndRoll(t, e, fireball, 3, "Toren", "Brisa", "Pensantus")
	c.mustApply(t, e, p["Toren"][0])
	ids := []string{p["Brisa"][0], p["Pensantus"][0]}
	reqs := make([]*playv1.ApplyPendingDamageRequest, len(ids))
	for i, id := range ids {
		reqs[i] = &playv1.ApplyPendingDamageRequest{CampaignId: c.campaignID, EncounterId: e.GetId(), PendingDamageId: id, IdempotencyKey: newKey()}
	}
	errs := make([]error, len(ids))
	var wg sync.WaitGroup
	for i := range reqs {
		wg.Go(func() {
			_, errs[i] = c.master.combat.ApplyPendingDamage(t.Context(), connect.NewRequest(reqs[i]))
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("ApplyPendingDamage(%d) at once error = %v", i, err)
		}
	}
}

// RN-10: a hidden creature's save that holds the combat (the area of one of the master's creatures asked it) lets the
// others' damage go in, and no player reads the creature, its save or a wait that names it.
func TestAHiddenCreaturesSaveHoldsNoOtherDamageAndIsNotTold(t *testing.T) {
	t.Parallel()
	a := newCastingParty(t)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{1},
		players: map[string]int32{"Toren": 10, "Pensantus": 5, "Brisa": 1}, setup: true, theatre: true,
	})
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) { r.CreatureKey, r.Count, r.Hidden = houndKey, 1, new(false) })
	const hound = "Cão infernal"
	e = a.passTo(t, a.begin(t, a.get(t, a.master)), hound)
	a.mustAddEffect(t, e, "spell:bless", []string{"Goblin"}, withCaster(t, a, "Goblin"))
	goblin := a.id(t, "Goblin")

	players := []*user{a.caio, a.ana, a.bia}
	labels := []string{"Toren", "Pensantus", "Brisa"}
	streams := []*watcher{a.caio.watch(t, a.campaignID), a.ana.watch(t, a.campaignID), a.bia.watch(t, a.campaignID)}
	for _, w := range streams {
		w.ready(t)
	}
	res := a.mustUseAction(t, a.master, e, hound, fireBreath, append([]string{"Goblin"}, labels...))
	a.mustDamage(t, a.master, e, hitOn(res, goblin).GetPendingDamageId(), typedDamage(6))
	w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
	if w.GetReactorId() != goblin || w.GetHoldsNothing() || !byLabel(t, a.get(t, a.master), "Goblin").GetHidden() {
		t.Fatalf("the save = %v, want one that holds, of the hidden Goblin", w)
	}
	a.mustApplyBut(t, e, goblin, res.GetResult().GetPendingDamages())

	a.master.markCurrentMap(t, a.campaignID, a.mapID, streams...)
	for i, u := range players {
		enc := a.get(t, u)
		if len(enc.GetReactionWindows()) != 0 {
			t.Errorf("%s reads the windows %v", labels[i], enc.GetReactionWindows())
		}
		options, err := a.options(t, u, e, labels[i])
		if err != nil {
			t.Fatalf("GetTurnOptions(%s) error = %v", labels[i], err)
		}
		read := []proto.Message{enc, a.log(t, u, e), options}
		for _, ev := range streams[i].beforeMarker(t) {
			read = append(read, ev)
		}
		wantNoneNames(t, labels[i], read, goblin, "Goblin")
	}
}

// mustApplyBut applies every damage but the one on the creature.
func (a *armed) mustApplyBut(t *testing.T, e *playv1.Encounter, but string, pendings []*playv1.PendingDamage) {
	t.Helper()
	for _, p := range pendings {
		if p.GetTargetId() == but {
			continue
		}
		if got, err := a.settle(t, a.master, e, p.GetId(), true); err != nil || got.GetStatus() != playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_APPLIED {
			t.Fatalf("ApplyPendingDamage() beside the hidden save = %v, %v; want it applied", got, err)
		}
	}
}

// wantNoneNames checks that nothing a player reads holds one of the names of a hidden creature.
func wantNoneNames(t *testing.T, player string, read []proto.Message, names ...string) {
	t.Helper()
	for _, m := range read {
		raw, err := protojson.Marshal(m)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		for _, name := range names {
			if strings.Contains(string(raw), name) {
				t.Errorf("%s is told of the hidden creature: %s", player, raw)
			}
		}
	}
}
