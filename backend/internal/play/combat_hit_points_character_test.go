package play

import (
	"maps"
	"sync"
	"sync/atomic"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dbtest"
)

// The master's hand on the hit points of a player's character (AdjustCombatantHitPoints): the numbers are the
// vitals', and a damage goes the road of an applied damage.

// hand calls AdjustCombatantHitPoints on a combatant and fails the test on an error.
func (a *armed) hand(t *testing.T, label string, edit func(*playv1.AdjustCombatantHitPointsRequest)) *playv1.AdjustCombatantHitPointsResponse {
	t.Helper()
	res, err := a.master.combat.AdjustCombatantHitPoints(t.Context(), connect.NewRequest(a.handRequest(t, label, edit)))
	if err != nil {
		t.Fatalf("AdjustCombatantHitPoints(%s) error = %v", label, err)
	}
	return res.Msg
}

func (a *armed) handRequest(t *testing.T, label string, edit func(*playv1.AdjustCombatantHitPointsRequest)) *playv1.AdjustCombatantHitPointsRequest {
	t.Helper()
	e := a.get(t, a.master)
	req := &playv1.AdjustCombatantHitPointsRequest{CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, label), IdempotencyKey: newKey()}
	edit(req)
	return req
}

// sheet is the numbers the hand changes, as the master reads them.
type sheet struct{ hp, temp, saveFailures int32 }

func (a *armed) sheetNow(t *testing.T) sheet {
	t.Helper()
	v := a.vitals(t, a.toren)
	return sheet{v.GetHitPointsCurrent(), v.GetHitPointsTemporary(), byLabel(t, a.get(t, a.master), "Toren").GetDeathFailures()}
}

func (a *armed) wantSheet(t *testing.T, after string, want sheet) {
	t.Helper()
	if got := a.sheetNow(t); got != want {
		t.Errorf("Toren after %s = %+v, want %+v", after, got, want)
	}
}

func setTempHP(n int32) func(*playv1.AdjustCharacterVitalsRequest) {
	return func(r *playv1.AdjustCharacterVitalsRequest) { r.HitPointsTemporary = &n }
}

func TestTheMastersDamageHealAndExactValueOnACharacter(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	a.threeAndAGoblin(t)
	top := a.vitals(t, a.toren).GetHitPointsMax()
	a.correct(t, a.toren, setTempHP(4))

	a.hand(t, "Toren", damageHP(6))
	a.wantSheet(t, "a damage of 6 over 4 temporary", sheet{hp: top - 2})
	a.hand(t, "Toren", damageHP(top))
	a.wantSheet(t, "a damage that drops it", sheet{})
	if !hasCondition(a.get(t, a.master), t, "Toren", "condition:prone") {
		t.Error("Toren is not prone after the fall")
	}
	a.correct(t, a.toren, setTempHP(3))
	a.hand(t, "Toren", damageHP(9999))
	a.wantSheet(t, "a damage at 0", sheet{temp: 3})
	a.hand(t, "Toren", healHP(5))
	a.wantSheet(t, "a heal from 0", sheet{hp: 5, temp: 3})
	a.hand(t, "Toren", actionsRestSetHP(2))
	a.wantSheet(t, "an exact value", sheet{hp: 2, temp: 3})
	a.hand(t, "Toren", actionsRestSetHP(0))
	a.wantSheet(t, "an exact 0", sheet{temp: 3})
	a.hand(t, "Toren", actionsRestSetHP(top))
	a.wantSheet(t, "an exact value from 0", sheet{hp: top, temp: 3})

	_, err := a.master.combat.AdjustCombatantHitPoints(t.Context(), connect.NewRequest(a.handRequest(t, "Toren", actionsRestSetHP(top+1))))
	wantCode(t, "an exact value over the maximum", err, connect.CodeInvalidArgument)
	a.wantSheet(t, "the refusal", sheet{hp: top, temp: 3})

	// Massive damage kills (SRD 5.1); the dead regain nothing and their numbers stay.
	a.hand(t, "Toren", damageHP(9999))
	a.wantSheet(t, "massive damage", sheet{saveFailures: 3})
	a.hand(t, "Toren", healHP(7))
	a.wantSheet(t, "a heal of the dead", sheet{saveFailures: 3})
	a.hand(t, "Toren", actionsRestSetHP(7))
	a.wantSheet(t, "an exact value on the dead", sheet{saveFailures: 3})
}

func TestTheMastersDamageSpendsRelentlessEndurance(t *testing.T) {
	t.Parallel()
	a, _ := raceFight(t, "race:half-orc", "class:fighter", 1)
	a.hand(t, "Ragna", damageHP(a.vitals(t, a.toren).GetHitPointsCurrent()))
	v := a.vitals(t, a.toren)
	if used, _ := resourceUsed(v, "relentless_endurance"); v.GetHitPointsCurrent() != 1 || used != 1 {
		t.Errorf("hit points = %d and uses = %d, want 1 and 1", v.GetHitPointsCurrent(), used)
	}
}

// concentratingPensantus is a running fight in which Pensantus concentrates on Web.
func concentratingPensantus(t *testing.T) *armed {
	t.Helper()
	a := newCasters(t)
	a.closeFight(t)
	a.concentrate(t, "Pensantus", webSpell)
	return a
}

func TestTheMastersDamageOnAConcentratingCharacter(t *testing.T) {
	t.Parallel()
	a := concentratingPensantus(t)
	res := a.hand(t, "Pensantus", damageHP(2))
	if res.GetConcentrationDc() != 10 {
		t.Errorf("concentration DC = %d, want 10", res.GetConcentrationDc())
	}
	a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)

	for name, edit := range map[string]func(*playv1.AdjustCombatantHitPointsRequest){"a damage": damageHP(9999), "an exact 0": actionsRestSetHP(0)} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := concentratingPensantus(t)
			a.hand(t, "Pensantus", edit)
			if got := byLabel(t, a.get(t, a.master), "Pensantus").GetConcentrationSpell(); got != "" {
				t.Errorf("Pensantus concentrates on %q at 0, want nothing", got)
			}
			if n := concentrationEndedLines(t, a, webSpell); n != 1 {
				t.Errorf("concentration ended lines = %d, want 1", n)
			}
		})
	}
}

func TestTheMastersHandInABeastForm(t *testing.T) {
	t.Parallel()
	s, _ := formWolfFight(t, 3)
	own := s.vitals(t, s.bri).GetHitPointsCurrent()
	s.hand(t, "Sálvia", actionsRestSetHP(6))
	if got := s.pools(t); got != (shapePools{temp: 3, beast: 6}) {
		t.Errorf("pools after the exact value = %+v, want 3 temporary and 6 of the beast", got)
	}
	s.hand(t, "Sálvia", healHP(2))
	s.hand(t, "Sálvia", damageHP(13)) // 3 temporary, 8 of the beast, 2 carried over
	v := s.vitals(t, s.bri)
	if v.GetWildShape() != nil || v.GetHitPointsCurrent() != own-2 || v.GetHitPointsTemporary() != 0 {
		t.Errorf("after the blow: form %v, hit points %d and %d temporary; want none, %d and 0", v.GetWildShape(), v.GetHitPointsCurrent(), v.GetHitPointsTemporary(), own-2)
	}
}

func TestUndoOfTheMastersHandOnACharacterGivesEverythingBack(t *testing.T) {
	t.Parallel()
	fight := func(t *testing.T, prep func(*armed)) *armed {
		t.Helper()
		a := newArmed(t)
		a.threeAndAGoblin(t)
		if prep != nil {
			prep(a)
		}
		return a
	}
	down := func(t *testing.T) func(*armed) { t.Helper(); return func(a *armed) { a.correct(t, a.toren, hpIs(0)) } }
	// As after the undo of an applied damage: the question stays, closed, and the line of a form that ended stays.
	closedSave := deltaOf("+", "db", "reaction_windows[#21].", "closed_reason=trigger_gone | encounter_id=#9 | group_id=#20 | hold_id=<nil> | kind=concentration_save | outcome=<nil> | pending_damage_id=<nil> | reactor_id=#4 | status=closed | step=1 | trigger.pending=#4 | trigger.spell=spell:web | trigger.taken=2 | trigger.target=#4")
	formLine := deltaOf("+", "ana bia caio master", "log ", "R1 WILD_SHAPE id=#28 Sálvia>")
	// The restored effect writes its two conditions in the other order.
	reordered := append(deltaOf("+", "db", "combatants[#5].", "conditions[0]=condition:prone | conditions[1]=condition:unconscious"),
		deltaOf("-", "db", "combatants[#5].", "conditions[0]=condition:unconscious | conditions[1]=condition:prone")...)
	for _, c := range []struct {
		name string
		want undoDelta
		prep func(t *testing.T) *armed
		who  string
		edit func(*playv1.AdjustCombatantHitPointsRequest)
	}{
		{"a damage over temporary hit points", nil, func(t *testing.T) *armed {
			t.Helper()
			return fight(t, func(a *armed) { a.correct(t, a.toren, setTempHP(4)) })
		}, "Toren", damageHP(6)},
		{"a damage that drops", nil, func(t *testing.T) *armed { t.Helper(); return fight(t, nil) }, "Toren", damageHP(15)},
		{"massive damage", nil, func(t *testing.T) *armed { t.Helper(); return fight(t, nil) }, "Toren", damageHP(9999)},
		{"a heal from 0", nil, func(t *testing.T) *armed { t.Helper(); return fight(t, down(t)) }, "Toren", healHP(5)},
		{"an exact 0", nil, func(t *testing.T) *armed { t.Helper(); return fight(t, nil) }, "Toren", actionsRestSetHP(0)},
		{"an exact value from 0", nil, func(t *testing.T) *armed { t.Helper(); return fight(t, down(t)) }, "Toren", actionsRestSetHP(4)},
		{"Relentless Endurance", nil, func(t *testing.T) *armed {
			t.Helper()
			a, _ := raceFight(t, "race:half-orc", "class:fighter", 1)
			return a
		}, "Ragna", damageHP(12)},
		{"a concentration save owed", closedSave, concentratingPensantus, "Pensantus", damageHP(2)},
		{"a concentration ended at 0", nil, concentratingPensantus, "Pensantus", damageHP(9999)},
		{"an exact 0 while concentrating", nil, concentratingPensantus, "Pensantus", actionsRestSetHP(0)},
		{"a beast that falls", formLine, func(t *testing.T) *armed { t.Helper(); s, _ := formWolfFight(t, 3); return s.armed }, "Sálvia", damageHP(16)},
		{"a beast set to 0", formLine, func(t *testing.T) *armed { t.Helper(); s, _ := formWolfFight(t, 3); return s.armed }, "Sálvia", actionsRestSetHP(0)},
		{"a damage with temporary hit points typed", nil, func(t *testing.T) *armed { t.Helper(); return fight(t, nil) }, "Toren", damageAndTempHP(3, 6)},
		{"a drop a feature answers", nil, stubbornFight, "Ragna", damageHP(12)},
		{"an effect the damage ends", reordered, sleepingToren, "Toren", damageHP(2)},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			a := c.prep(t)
			w := newUndoWatch(t, a)
			w.run(t, c.name, c.want, func() { a.hand(t, c.who, c.edit) })
		})
	}
}

func damageAndTempHP(damage, temp int32) func(*playv1.AdjustCombatantHitPointsRequest) {
	return func(r *playv1.AdjustCombatantHitPointsRequest) {
		damageHP(damage)(r)
		r.HitPointsTemporary = &temp
	}
}

// stubbornFight is a fight in which Ragna has a feature that answers a drop to 0 hit points.
func stubbornFight(t *testing.T) *armed {
	t.Helper()
	a := stubbornTable(t)
	fxFight(t, a)
	a.hurt(t, a.toren, 5)
	return a
}

// sleepingToren is a fight in which Toren sleeps by an effect that damage ends.
func sleepingToren(t *testing.T) *armed {
	t.Helper()
	a := newArmed(t)
	a.mustAddEffect(t, a.threeAndAGoblin(t), "spell:sleep", []string{"Toren"}, nil)
	return a
}

// The hit points are back, and so is the rage the fall ended.
func TestUndoOfTheMastersHandThatEndedARage(t *testing.T) {
	t.Parallel()
	a, e := berserkerTable(t, 3, "subclass:berserker")
	if _, err := a.rage(t, e, false); err != nil {
		t.Fatalf("TakeAction(Rage) error = %v", err)
	}
	top := a.vitals(t, a.bri).GetHitPointsCurrent()
	a.hand(t, "Brisa", actionsRestSetHP(0))
	if chip := frenzyChip(t, a.get(t, a.master)); chip != nil {
		t.Fatalf("Brisa's rage after the fall = %v, want none", chip)
	}
	a.mustUndo(t, a.get(t, a.master))
	if got, chip := a.vitals(t, a.bri).GetHitPointsCurrent(), frenzyChip(t, a.get(t, a.master)); got != top || chip == nil {
		t.Errorf("after the undo: %d hit points and the rage %v, want %d and the rage back", got, chip, top)
	}
}

// An applied damage that drops a raging barbarian ends the rage, and its undo brings it back.
func TestUndoOfAnAppliedDamageThatEndedARage(t *testing.T) {
	t.Parallel()
	a, e := berserkerTable(t, 3, "subclass:berserker")
	if _, err := a.rage(t, e, false); err != nil {
		t.Fatalf("TakeAction(Rage) error = %v", err)
	}
	a.execSQL(t, `UPDATE combatants SET attacked_hostile = true WHERE id = $1`, a.id(t, "Brisa"))
	a.mustEndTurn(t, a.master, e)
	a.correct(t, a.bri, hpIs(1))
	a.h.roller.queue(19, 3)
	hit := a.mustAttack(t, a.caio, e, "Toren", rapier, "Brisa", inAppRoll)
	a.mustDamage(t, a.caio, e, hit.GetPendingDamage().GetId(), inAppDamage)
	if _, err := a.settle(t, a.master, e, hit.GetPendingDamage().GetId(), true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	if chip := frenzyChip(t, a.get(t, a.master)); chip != nil {
		t.Fatalf("Brisa's rage after the fall = %v, want none", chip)
	}
	a.mustUndo(t, a.get(t, a.master))
	if chip := frenzyChip(t, a.get(t, a.master)); chip == nil {
		t.Error("after the undo Brisa does not rage, want the rage back")
	}
}

// TestTwoDamagesOfTheMasterAtOnceBothCount: the two corrections take turns, by the session's lock and, without it, by the
// SERIALIZABLE transactions: both damages count, and the line of the second starts where the first one ended.
func TestTwoDamagesOfTheMasterAtOnceBothCount(t *testing.T) {
	t.Parallel()
	dbtest.PoolSize(t, 2)
	a := newArmed(t)
	e := a.threeAndAGoblin(t)
	top := a.vitals(t, a.toren).GetHitPointsCurrent()
	start := dbtest.NewBarrier(2)
	var met atomic.Int32
	a.h.svc.afterSightRead = func(string) { // both have read the combat and neither has begun to write
		if met.Add(1) <= 2 {
			start.Wait()
		}
	}
	var wg sync.WaitGroup
	for _, n := range []int32{2, 3} {
		req := a.handRequest(t, "Toren", damageHP(n))
		wg.Go(func() {
			if _, err := a.master.combat.AdjustCombatantHitPoints(t.Context(), connect.NewRequest(req)); err != nil {
				t.Errorf("AdjustCombatantHitPoints() error = %v", err)
			}
		})
	}
	wg.Wait()
	if got := a.vitals(t, a.toren).GetHitPointsCurrent(); got != top-5 {
		t.Errorf("hit points = %d, want %d", got, top-5)
	}
	left := map[int32]int32{} // what each damage left
	for _, l := range a.logEntries(t, a.master, e) {
		if l.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_HIT_POINTS_ADJUSTED {
			left[-l.GetHitPointsDelta()] = l.GetHitPointsAfter()
		}
	}
	twoFirst, threeFirst := map[int32]int32{2: top - 2, 3: top - 5}, map[int32]int32{3: top - 3, 2: top - 5}
	if !maps.Equal(left, twoFirst) && !maps.Equal(left, threeFirst) {
		t.Errorf("the damages left %v, want one after the other: %v or %v", left, twoFirst, threeFirst)
	}
}

// TestTheLineOfACharactersCorrection: the master and the character's player read the numbers, the others read the
// line without them.
func TestTheLineOfACharactersCorrection(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.threeAndAGoblin(t)
	top := a.vitals(t, a.toren).GetHitPointsCurrent()
	a.hand(t, "Toren", actionsRestSetHP(top-3))
	toren := a.id(t, "Toren")
	for _, p := range []struct {
		who   *user
		reads bool
	}{{a.master, true}, {a.caio, true}, {a.ana, false}, {a.bia, false}} {
		a.wantCorrectionLine(t, p.who, e, toren, p.reads, top-3)
	}
}

// wantCorrectionLine checks the one line of Toren's correction of -3 hit points as who reads it.
func (a *armed) wantCorrectionLine(t *testing.T, who *user, e *playv1.Encounter, toren string, reads bool, after int32) {
	t.Helper()
	var lines []*playv1.CombatLogEntry
	for _, l := range a.logEntries(t, who, e) {
		if l.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_HIT_POINTS_ADJUSTED {
			lines = append(lines, l)
		}
	}
	if len(lines) != 1 || lines[0].GetTargetId() != toren {
		t.Fatalf("the reader (numbers %t) has %v, want one line on Toren", reads, lines)
	}
	line := lines[0]
	if reads && (line.GetHitPointsDelta() != -3 || line.HitPointsAfter == nil || line.GetHitPointsAfter() != after) {
		t.Errorf("the line = %v, want -3 and %d", line, after)
	}
	if !reads && (line.GetHitPointsDelta() != 0 || line.HitPointsAfter != nil) {
		t.Errorf("another player reads the numbers: %v", line)
	}
}

// The save the hand asked can be answered, and the answer taken back.
func TestAnsweringTheSaveTheMastersDamageAsked(t *testing.T) {
	t.Parallel()
	a := concentratingPensantus(t)
	a.hand(t, "Pensantus", damageHP(2))
	w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
	e := a.get(t, a.master)
	if err := a.concentrationSaveFor(t, a.ana, e, w.GetId(), func(r *playv1.ResolveConcentrationSaveRequest) {
		r.Roll = &playv1.ResolveConcentrationSaveRequest_D20Face{D20Face: 1}
	}); err != nil {
		t.Fatalf("ResolveConcentrationSave() error = %v", err)
	}
	if got := byLabel(t, a.get(t, a.master), "Pensantus").GetConcentrationSpell(); got != "" {
		t.Fatalf("Pensantus concentrates on %q after a failed save, want nothing", got)
	}
	if err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId()); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	if got := byLabel(t, a.get(t, a.master), "Pensantus").GetConcentrationSpell(); got != webSpell {
		t.Errorf("Pensantus concentrates on %q after the undo, want %q", got, webSpell)
	}
	a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
}
