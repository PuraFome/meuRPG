package play

import (
	"sync"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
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
		a := newArmed(t)
		a.threeAndAGoblin(t)
		if prep != nil {
			prep(a)
		}
		return a
	}
	down := func(t *testing.T) func(*armed) { return func(a *armed) { a.correct(t, a.toren, hpIs(0)) } }
	for _, c := range []struct {
		name string
		prep func(t *testing.T) *armed
		who  string
		edit func(*playv1.AdjustCombatantHitPointsRequest)
	}{
		{"a damage over temporary hit points", func(t *testing.T) *armed { return fight(t, func(a *armed) { a.correct(t, a.toren, setTempHP(4)) }) }, "Toren", damageHP(6)},
		{"a damage that drops", func(t *testing.T) *armed { return fight(t, nil) }, "Toren", damageHP(15)},
		{"massive damage", func(t *testing.T) *armed { return fight(t, nil) }, "Toren", damageHP(9999)},
		{"a heal from 0", func(t *testing.T) *armed { return fight(t, down(t)) }, "Toren", healHP(5)},
		{"an exact 0", func(t *testing.T) *armed { return fight(t, nil) }, "Toren", actionsRestSetHP(0)},
		{"an exact value from 0", func(t *testing.T) *armed { return fight(t, down(t)) }, "Toren", actionsRestSetHP(4)},
		{"Relentless Endurance", func(t *testing.T) *armed { a, _ := raceFight(t, "race:half-orc", "class:fighter", 1); return a }, "Ragna", damageHP(12)},
		{"a concentration save owed", concentratingPensantus, "Pensantus", damageHP(2)},
		{"a concentration ended at 0", concentratingPensantus, "Pensantus", damageHP(9999)},
		{"an exact 0 while concentrating", concentratingPensantus, "Pensantus", actionsRestSetHP(0)},
		{"a beast that falls", func(t *testing.T) *armed { s, _ := formWolfFight(t, 3); return s.armed }, "Sálvia", damageHP(16)},
		{"a beast set to 0", func(t *testing.T) *armed { s, _ := formWolfFight(t, 3); return s.armed }, "Sálvia", actionsRestSetHP(0)},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			a := c.prep(t)
			w := newUndoWatch(t, a)
			w.run(t, c.name, nil, func() { a.hand(t, c.who, c.edit) })
		})
	}
}

// TestTwoDamagesOfTheMasterAtOnceBothCount: the two corrections take turns under the session's lock.
func TestTwoDamagesOfTheMasterAtOnceBothCount(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	a.threeAndAGoblin(t)
	top := a.vitals(t, a.toren).GetHitPointsCurrent()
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
}

// TestTheLineOfACharactersCorrection: the master and the character's player read the numbers, the others read the
// line without them; by AdjustCombatantHitPoints and by AdjustCharacterVitals alike.
func TestTheLineOfACharactersCorrection(t *testing.T) {
	t.Parallel()
	for name, correct := range map[string]func(*testing.T, *armed, int32){
		"the hand in the combat": func(t *testing.T, a *armed, hp int32) { a.hand(t, "Toren", actionsRestSetHP(hp)) },
		"Ajustar":                func(t *testing.T, a *armed, hp int32) { a.correct(t, a.toren, hpIs(hp)) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newArmed(t)
			e := a.threeAndAGoblin(t)
			top := a.vitals(t, a.toren).GetHitPointsCurrent()
			correct(t, a, top-3)
			toren := a.id(t, "Toren")
			for _, p := range []struct {
				who   *user
				reads bool
			}{{a.master, true}, {a.caio, true}, {a.ana, false}, {a.bia, false}} {
				a.wantCorrectionLine(t, p.who, e, toren, p.reads, top-3)
			}
		})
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
