package leaktest

import (
	"slices"
	"strings"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The mark a weapon cantrip leaves and the damage its bearer's move fires (#868, RN-10, RN-20). Caio is the caster's
// player; Ana is another player, or the target's when the target is Pensantus; the table screen writes no line of an
// effect. When Caio does not see the creature, the players read after its move what they read before it.

const (
	markChip  = "Sofre dano se se mover"
	markDice  = "1d8"
	markSpell = "Lâmina de Brasa"
)

// markedTable is a table where Toren's cantrip has hit the target, whose turn it is.
func markedTable(t *testing.T, target string) *rollsTable {
	t.Helper()
	var key string
	rt := newRollsTableWith(t, func(rt *rollsTable) {
		w, ctx := rt.world, rt.t.Context()
		key = must(w.master.table.CreateTableEntry(ctx, rq(&rulesv1.CreateTableEntryRequest{
			CampaignId: w.campaign, Body: &rulesv1.CreateTableEntryRequest_TableSpell{TableSpell: &rulesv1.TableSpell{
				NamePt: markSpell, Level: 0, SchoolKey: "school:evocation",
				CastingTime: &rulesv1.TableSpellCastingTime{Unit: rulesv1.CastingTimeUnit_CASTING_TIME_UNIT_ACTION, Amount: 1},
				Range:       &rulesv1.TableSpellRange{Kind: rulesv1.SpellRangeKind_SPELL_RANGE_KIND_TOUCH},
				Duration:    &rulesv1.TableSpellDuration{Kind: rulesv1.SpellDurationKind_SPELL_DURATION_KIND_INSTANTANEOUS},
				Components:  &rulesv1.TableSpellComponents{Verbal: true},
				ClassKeys:   []string{"class:wizard"}, DescPt: []string{"Uma magia da mesa."},
				Target:       &rulesv1.TableSpellTarget{Kind: rulesv1.TableSpellTargetKind_TABLE_SPELL_TARGET_KIND_CREATURE},
				WeaponAttack: &rulesv1.TableSpellWeaponAttack{OnMove: &rulesv1.TableSpellTierDamage{DamageTypeKey: "damage-type:thunder", PerTier: markDice}},
			}},
		}))).GetEntry().GetKey()
		sheet := w.toren.GetSheet()
		full := sheet.GetFull()
		full.Classes = append(full.Classes, &charactersv1.ClassLevel{ClassKey: "class:wizard", Level: 1}) // level 5: the dice start there
		full.CantripKeys = []string{key}
		full.BaseScores.Intelligence = 14
		w.toren = must(w.master.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
			CampaignId: w.campaign, CharacterId: w.toren.GetId(), Revision: w.toren.GetRevision(), Name: w.toren.GetName(), Sheet: sheet,
		}))).GetCharacter()
	})
	rt.toTurn(labelToren)
	if target == labelPens {
		rt.forceTo(labelPens, 3, 6) // beside Toren: the dagger reaches no farther
	}
	hit := rt.mustAttack(rt.master, labelToren, key+"@"+dagger, target, []int32{15}, nil).GetPendingDamage()
	rt.damage(rt.master, hit.GetId(), func(r *playv1.RollDamageRequest) {
		r.ExtrasChosen, r.Roll = true, &playv1.RollDamageRequest_TypedSum{TypedSum: 3}
	})
	if target == labelPens {
		must(rt.master.combat.ApplyPendingDamage(t.Context(), rq(&playv1.ApplyPendingDamageRequest{
			CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), PendingDamageId: hit.GetId(), IdempotencyKey: newKey(),
		})))
		rt.forceTo(labelPens, 10, 10) // a forced move fires no mark
	}
	rt.toTurn(target)
	return rt
}

// forceTo puts a combatant on a square, as the master: a forced move.
func (rt *rollsTable) forceTo(label string, col, row int32) {
	must(rt.master.combat.MoveCombatant(rt.t.Context(), rq(&playv1.MoveCombatantRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[label], IdempotencyKey: newKey(), Col: col, Row: row, Forced: true,
	})))
}

// moveMarked walks the target one square, by its own side.
func (rt *rollsTable) moveMarked(p *person, target string, col, row int32) {
	must(p.combat.MoveCombatant(rt.t.Context(), rq(&playv1.MoveCombatantRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[target], IdempotencyKey: newKey(), Col: col, Row: row,
	})))
}

// effectDamageLines are the damage lines of effects p reads.
func (rt *rollsTable) effectDamageLines(p *person) []*playv1.CombatLogEffect {
	var out []*playv1.CombatLogEffect
	for _, r := range rt.logOf(p).GetRounds() {
		for _, en := range r.GetEntries() {
			if en.GetEffect().GetChange() == playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_DAMAGE {
				out = append(out, en.GetEffect())
			}
		}
	}
	return out
}

// withoutIDs is what a read says with no random id in it, which may hold the letters of the dice ("11521d84").
func withoutIDs(m proto.Message) string { return uuidText.ReplaceAllString(jsonOf(m), "") }

// waitingDamages are the damages still to roll p reads in the options of the combatant.
func (rt *rollsTable) waitingDamages(p *person, label string) []*playv1.PendingDamage {
	return slices.DeleteFunc(rt.optionsOf(p, label).GetPendingDamages(), func(d *playv1.PendingDamage) bool {
		return d.GetStatus() != playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_AWAITING_ROLL
	})
}

// chipsOf are the words of the target's chips as p reads them; nil when p is not sent the target.
func (rt *rollsTable) chipsOf(p *person, target string) []string {
	var out []string
	for _, l := range rt.combatantOf(p, target).GetEffectLabels() {
		out = append(out, l.GetTextPt())
	}
	return out
}

// screenSaysNothing checks the table screen shows the combat and nothing of the mark or its damage.
func (rt *rollsTable) screenSaysNothing(t *testing.T, step string) {
	t.Helper()
	stage := must(rt.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: rt.campaign}))).GetStage()
	if len(stage.GetCombat().GetOrder()) == 0 {
		t.Fatalf("%s: the table screen shows no combat, so the scan proves nothing: %v", step, stage)
	}
	text := withoutIDs(stage.GetCombat())
	for _, needle := range []string{markDice, "de dano se", "se mover", "moveMarkNamePt"} {
		if strings.Contains(text, needle) {
			t.Errorf("%s: the table screen says %q: %s", step, needle, text)
		}
	}
}

// The chip, the line and the waiting damage of a marked creature everyone sees, and of Pensantus.
func TestTheMarkOfAMoveAndItsDamageReachWhoReadsThem(t *testing.T) {
	for _, target := range []string{"Esqueleto", labelPens} {
		t.Run(target, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("%v", r)
				}
			}()
			rt := markedTable(t, target)
			mover, col, row := rt.master, int32(5), int32(5)
			if target == labelPens {
				mover, col, row = rt.ana, 9, 10
			}
			rt.wantChips(t, target)
			rt.screenSaysNothing(t, "marked")
			rt.moveMarked(mover, target, col, row)
			open := rt.wantWaitingMark(t, target)
			rt.wantMarkNamed(t)
			rt.screenSaysNothing(t, "waiting")
			rt.damage(rt.caio, open, func(r *playv1.RollDamageRequest) { r.Roll = &playv1.RollDamageRequest_TypedSum{TypedSum: 5} })
			rt.wantMarkLines(t, false, 5)
			rt.screenSaysNothing(t, "rolled")
		})
	}
}

// wantChips checks everyone reads the mark's chip, and that another player reads no dice on a creature of the master's.
func (rt *rollsTable) wantChips(t *testing.T, target string) {
	t.Helper()
	for _, p := range []*person{rt.master, rt.caio, rt.ana} {
		if !slices.Contains(rt.chipsOf(p, target), markChip) {
			t.Errorf("%s reads the chips %v, want the mark's", p.name, rt.chipsOf(p, target))
		}
	}
	if target != labelPens && strings.Contains(withoutIDs(rt.combatantOf(rt.ana, target)), markDice) {
		t.Errorf("Ana reads the dice of the mark: %s", jsonOf(rt.combatantOf(rt.ana, target)))
	}
}

// wantWaitingMark checks the reads after the move and returns the waiting damage's id.
func (rt *rollsTable) wantWaitingMark(t *testing.T, target string) string {
	t.Helper()
	for _, p := range []*person{rt.master, rt.caio, rt.ana} {
		if slices.Contains(rt.chipsOf(p, target), markChip) {
			t.Errorf("%s still reads the mark after the move", p.name)
		}
	}
	rt.wantMarkLines(t, true, 0)
	open, masters := rt.waitingDamages(rt.caio, labelToren), rt.waitingDamages(rt.master, labelToren)
	if len(open) != 1 || len(masters) != 1 {
		t.Fatalf("Caio reads the damages %v, the master %v, want one each", open, masters)
	}
	if got := rt.waitingDamages(rt.ana, labelPens); len(got) != 0 {
		t.Errorf("Ana reads the damages %v, want none of the caster's", got)
	}
	return open[0].GetId()
}

// wantMarkNamed checks the waiting damage names the mark's spell (move_mark_name_pt) to the caster's player and the
// master, and that no read of another player carries the field.
func (rt *rollsTable) wantMarkNamed(t *testing.T) {
	t.Helper()
	for _, p := range []*person{rt.master, rt.caio} {
		if open := rt.waitingDamages(p, labelToren); len(open) != 1 || open[0].GetMoveMarkNamePt() != markSpell {
			t.Errorf("%s reads the damages %v, want one that names %s", p.name, open, markSpell)
		}
	}
	reads := jsonOf(rt.optionsOf(rt.ana, labelPens)) + jsonOf(rt.encounterOf(rt.ana)) + jsonOf(rt.logOf(rt.ana))
	if strings.Contains(reads, "moveMarkNamePt") {
		t.Errorf("Ana reads the name of the mark: %s", reads)
	}
}

// wantMarkLines checks the one damage line of the master, Caio and Ana.
func (rt *rollsTable) wantMarkLines(t *testing.T, awaits bool, amount int32) {
	t.Helper()
	for _, p := range []*person{rt.master, rt.caio, rt.ana} {
		if lines := rt.effectDamageLines(p); len(lines) != 1 || lines[0].GetAwaitsRoll() != awaits || lines[0].GetAmount() != amount {
			t.Errorf("%s reads the damage lines %v, want one, waiting = %v, of %d", p.name, lines, awaits, amount)
		}
	}
}

// playersReads is what the players read of the fight: the order, the wait, the log and the caster's waiting damages.
func (rt *rollsTable) playersReads() map[string]string {
	out := map[string]string{}
	for _, p := range []*person{rt.caio, rt.ana} {
		e := rt.encounterOf(p)
		var b strings.Builder
		for _, c := range e.GetCombatants() {
			b.WriteString(jsonOf(c) + "\n")
		}
		b.WriteString(e.GetReactionWait().GetTitlePt() + "\n" + jsonOf(rt.logOf(p)))
		out[p.name] = b.String()
	}
	for _, d := range rt.waitingDamages(rt.caio, labelToren) {
		out[rt.caio.name] += "\nwaits " + jsonOf(d)
	}
	return out
}

// A creature Caio does not see moves with the mark: nothing a player reads changes, waiting or rolled, and only the
// master reads the damage and its line.
func TestTheDamageOfAMarkOnAnUnseenCreatureReachesNoPlayer(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%v", r)
		}
	}()
	const target = "Esqueleto"
	rt := markedTable(t, target)
	m := rt.master
	must(m.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[target], IdempotencyKey: newKey(), Hidden: true,
	})))
	before := rt.playersReads()
	same := func(step string) {
		t.Helper()
		for who, got := range rt.playersReads() {
			if got != before[who] {
				t.Errorf("%s: %s reads\n%s\nand before the move\n%s", step, who, got, before[who])
			}
		}
		rt.screenSaysNothing(t, step)
	}
	rt.moveMarked(m, target, 5, 5)
	same("waiting")
	open := rt.waitingDamages(m, labelToren)
	if len(open) != 1 || len(rt.effectDamageLines(m)) != 1 {
		t.Fatalf("the master reads the damages %v and the lines %v, want one of each, so the comparison proves nothing", open, rt.effectDamageLines(m))
	}
	rt.damage(m, open[0].GetId(), func(r *playv1.RollDamageRequest) { r.Roll = &playv1.RollDamageRequest_TypedSum{TypedSum: 5} })
	same("rolled")
	if lines := rt.effectDamageLines(m); len(lines) != 1 || lines[0].GetAmount() != 5 {
		t.Errorf("the master reads the lines %v, want one of 5", lines)
	}
}

// A creature in the dark for Caio that Ana sees moves with the mark: Caio's reads do not change, Ana reads the mark
// gone and nothing of the damage, and only the master reads it (RN-10).
func TestTheDamageOfAMarkInTheDarkToTheCasterReachesNoPlayer(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%v", r)
		}
	}()
	const target = "Esqueleto"
	rt := markedTable(t, target)
	m := rt.master
	must(m.maps.SetMapFog(t.Context(), rq(&mapsv1.SetMapFogRequest{CampaignId: rt.campaign, MapId: rt.fogMap, GroupVision: new(false)})))
	rt.forceTo(labelPens, 15, 11) // beyond the wall of column 12, with the skeleton: Toren sees neither
	rt.forceTo(target, 14, 11)
	if rt.combatantOf(rt.caio, target) != nil || !slices.Contains(rt.chipsOf(rt.ana, target), markChip) {
		t.Fatal("want the skeleton out of Caio's sight and its chip in Ana's, or the comparison proves nothing")
	}
	before := rt.playersReads()[rt.caio.name]
	quiet := func(step string) {
		t.Helper()
		if got := rt.playersReads()[rt.caio.name]; got != before {
			t.Errorf("%s: Caio reads\n%s\nand before the move\n%s", step, got, before)
		}
		if slices.Contains(rt.chipsOf(rt.ana, target), markChip) {
			t.Errorf("%s: Ana still reads the mark", step)
		}
		if lines, waits := rt.effectDamageLines(rt.ana), rt.waitingDamages(rt.ana, labelPens); len(lines) != 0 || len(waits) != 0 {
			t.Errorf("%s: Ana reads the lines %v and the damages %v, want none", step, lines, waits)
		}
		if w := rt.encounterOf(rt.ana).GetReactionWait(); w != nil {
			t.Errorf("%s: Ana reads the wait %v", step, w)
		}
		rt.screenSaysNothing(t, step)
	}
	rt.moveMarked(m, target, 14, 10)
	quiet("waiting")
	open := rt.waitingDamages(m, labelToren)
	if len(open) != 1 || len(rt.effectDamageLines(m)) != 1 {
		t.Fatalf("the master reads the damages %v and the lines %v, want one of each", open, rt.effectDamageLines(m))
	}
	rt.damage(m, open[0].GetId(), func(r *playv1.RollDamageRequest) { r.Roll = &playv1.RollDamageRequest_TypedSum{TypedSum: 5} })
	quiet("rolled")
}
