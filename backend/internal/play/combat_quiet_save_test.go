package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	campaignsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaigns/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The quiet save: a creature with Legendary Resistance that the caster's player does not see. Its passed save lands with
// the cast, and its failed one waits in a window of the master's that holds nothing. These tests need the database
// (MEURPG_TEST_DATABASE_URL).

const hypnoticPattern = "spell:hypnotic-pattern"

// quietFight is resistFight with Pensantus at wizard level 5, with Fireball and Hypnotic Pattern, and the dragons the test
// names hidden.
func quietFight(t *testing.T, hidden []string, dragons ...string) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5,
			&rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}, []string{battleaxe}, nil)
		spells := []string{magicMissileSpell, burningHands, fireball, hypnoticPattern}
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 5,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt}, spells, spells)
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 16, Constitution: 14, Intelligence: 10, Wisdom: 16, Charisma: 8}, []string{maceKey}, []string{sacredFlame}, nil,
			[]string{cureWounds})
	})
	a, e := resistFightIn(t, a, adultRedDragon, dragons...)
	for _, name := range hidden {
		a.setHidden(t, e, name)
	}
	combat := a.get(t, a.master)
	return a, combat
}

func (a *armed) setHidden(t *testing.T, e *playv1.Encounter, label string) {
	t.Helper()
	if _, err := a.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, label), IdempotencyKey: newKey(), Hidden: true,
	})); err != nil {
		t.Fatalf("SetCombatantHidden(%s) error = %v", label, err)
	}
}

// quietWindow casts Burning Hands at the hidden Draco, whose Dexterity save rolls the face, and returns the master's window.
func quietWindow(t *testing.T, a *armed, face int) *playv1.ReactionWindow {
	t.Helper()
	a.h.roller.queue(face)
	res, err := a.holdAt(t, "Draco")
	if err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	if res.GetCast() == nil {
		t.Fatal("the cast waits, want it made at once")
	}
	return a.windowOf(t, a.master, resistKind)
}

func (a *armed) mustResist(t *testing.T, w *playv1.ReactionWindow, labels ...string) {
	t.Helper()
	if _, err := a.resistUse(t, a.master, a.get(t, a.master), w, labels...); err != nil {
		t.Fatalf("AnswerReaction() error = %v", err)
	}
}

func (a *armed) conditionsOf(t *testing.T, label string) []string {
	t.Helper()
	return byLabel(t, a.get(t, a.master), label).GetConditions()
}

func TestQuietSave_APassedSaveLandsWithTheCast(t *testing.T) {
	t.Parallel()
	a, _ := quietFight(t, []string{"Draco"}, "Draco")
	if w := quietWindow(t, a, 15); w != nil {
		t.Errorf("a passed save opened %v, want no window", w)
	}
	if half, found := a.damageTo(t, "Draco"); !found || !half {
		t.Errorf("Draco's damage: found %v half %v, want half damage waiting", found, half)
	}
}

func TestQuietSave_AFailedSaveHoldsNothing(t *testing.T) {
	t.Parallel()
	a, e := quietFight(t, []string{"Draco"}, "Draco")
	w := quietWindow(t, a, 1)
	offers := w.GetLegendaryResistance().GetOffers()
	if len(offers) != 1 || offers[0].GetD20() != 1 || offers[0].GetTotal() != 7 || offers[0].GetUsesLeft() != 3 {
		t.Fatalf("the offers = %v, want Draco's 1 with 3 uses", offers)
	}
	if _, found := a.damageTo(t, "Draco"); found || usedSlots(a.vitals(t, a.pens), 1) != 1 {
		t.Errorf("after the cast: damage %v, slots %d; want none and 1", found, usedSlots(a.vitals(t, a.pens), 1))
	}
	for _, u := range []*user{a.ana, a.caio, a.bia} {
		if got := a.windows(t, u); len(got) != 0 {
			t.Errorf("a player reads the windows %v", got)
		}
	}
	for _, u := range []*user{a.master, a.ana} {
		if wait := a.get(t, u).GetReactionWait(); wait != nil {
			t.Errorf("a wait %v, want none", wait)
		}
	}
	// The caster ends the turn and the next one acts with the window open.
	a.mustEndTurn(t, a.ana, e)
	a.mustEndTurn(t, a.master, e)
	a.mustResist(t, w, "Draco")
	if half, found := a.damageTo(t, "Draco"); !found || !half {
		t.Errorf("after the use: damage found %v half %v, want half", found, half)
	}
	if got := a.resistSpentBy(t, "Draco"); got != 1 {
		t.Errorf("uses spent = %d, want 1", got)
	}
	if a.windowOf(t, a.master, resistKind) != nil {
		t.Error("the window stays after its answer")
	}
}

func TestQuietSave_APassLandsTheKeptFailure(t *testing.T) {
	t.Parallel()
	a, _ := quietFight(t, []string{"Draco"}, "Draco")
	a.mustResist(t, quietWindow(t, a, 1))
	if half, found := a.damageTo(t, "Draco"); !found || half {
		t.Errorf("after the pass: damage found %v half %v, want the whole damage", found, half)
	}
	if got := a.resistSpentBy(t, "Draco"); got != 0 {
		t.Errorf("uses spent = %d, want 0", got)
	}
}

// Hypnotic Pattern leaves a condition and is held by concentration: the answer lands it only while the caster still
// concentrates on that cast.
func TestQuietSave_AConditionLandsWhileTheConcentrationLasts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		ends, resist bool
		want         bool
	}{
		{"let pass", false, false, true},
		{"used", false, true, false},
		{"concentration ended before the answer", true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, e := quietFight(t, []string{"Draco"}, "Draco")
			a.h.roller.queue(1)
			if _, err := a.cast(t, a.ana, a.get(t, a.master), "Pensantus", hypnoticPattern, slotOfLevel(3), a.at(t, "Draco"), noCastRoll); err != nil {
				t.Fatalf("CastSpell() error = %v", err)
			}
			w := a.windowOf(t, a.master, resistKind)
			if w == nil {
				t.Fatal("no window for the failed save")
			}
			if got := a.conditionsOf(t, "Draco"); len(got) != 0 {
				t.Errorf("conditions before the answer = %v", got)
			}
			if tc.ends {
				if _, err := a.conditions(t, a.master, e, "Pensantus", nil, false, true); err != nil {
					t.Fatalf("end the concentration: %v", err)
				}
			}
			if tc.resist {
				a.mustResist(t, w, "Draco")
			} else {
				a.mustResist(t, w)
			}
			if got := slices.Contains(a.conditionsOf(t, "Draco"), "condition:charmed"); got != tc.want {
				t.Errorf("Draco charmed = %v, want %v", got, tc.want)
			}
		})
	}
}

// One Fireball on a dragon the caster sees and one it does not: the cast waits for the seen one, and the quiet window
// opens when the cast lands.
func TestQuietSave_ASeenAndAnUnseenCreatureInOneCast(t *testing.T) {
	t.Parallel()
	a, _ := quietFight(t, []string{"Draco"}, "Draco", "Ignis")
	a.put(t, "Ignis", 8, 1)
	a.h.roller.queue(1, 1)
	res, err := a.cast(t, a.ana, a.get(t, a.master), "Pensantus", fireball, slotOfLevel(3), nil, func(r *playv1.CastSpellRequest) {
		r.Area = &playv1.CastSpellRequest_Origin{Origin: at(10, 4)}
	})
	if err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	if res.GetCast() != nil {
		t.Fatal("the cast was made, want it held for the seen dragon")
	}
	w := a.windowOf(t, a.master, resistKind)
	if offers := w.GetLegendaryResistance().GetOffers(); len(offers) != 1 || offers[0].GetCombatantId() != a.id(t, "Ignis") {
		t.Fatalf("the held cast offers %v, want Ignis alone", offers)
	}
	a.mustResist(t, w)
	if _, found := a.damageTo(t, "Ignis"); !found {
		t.Error("Ignis has no damage after the answer")
	}
	quiet := a.windowOf(t, a.master, resistKind)
	if offers := quiet.GetLegendaryResistance().GetOffers(); len(offers) != 1 || offers[0].GetCombatantId() != a.id(t, "Draco") {
		t.Fatalf("after the cast landed the window offers %v, want Draco alone", offers)
	}
	if wait := a.get(t, a.ana).GetReactionWait(); wait != nil {
		t.Errorf("a wait %v, want none", wait)
	}
}

func TestQuietSave_TheHiddenAreaRuleIsApplied(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		rule       campaignsv1.HiddenAreaHitRule
		wantHidden bool
	}{
		{"reveal", campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_REVEAL, false},
		{"keep hidden", campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_KEEP_HIDDEN, true},
		{"ask", campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_ASK, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, _ := quietFight(t, []string{"Draco"}, "Draco")
			a.setRules(t, func(r *campaignsv1.TableRules) { r.HiddenAreaHits = tc.rule })
			w := quietWindow(t, a, 1)
			if !byLabel(t, a.get(t, a.master), "Draco").GetHidden() {
				t.Error("Draco appeared before the answer")
			}
			questions := a.get(t, a.master).GetPendingHiddenReveals()
			if asks := tc.rule == campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_ASK; asks != (len(questions) == 1 && slices.Contains(questions[0].GetCombatantIds(), a.id(t, "Draco"))) {
				t.Errorf("the questions = %v, want one listing Draco: %v", questions, asks)
			}
			a.mustResist(t, w)
			if got := byLabel(t, a.get(t, a.master), "Draco").GetHidden(); got != tc.wantHidden {
				t.Errorf("Draco hidden after the answer = %v, want %v", got, tc.wantHidden)
			}
		})
	}
}

func TestQuietSave_TheWindowClosesWithNothingLanded(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		end  func(t *testing.T, a *armed, e *playv1.Encounter)
	}{
		{"the creature left", func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.removeReactionCombatant(t, e, "Draco")
		}},
		{"the combat ended", func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.endCombat(t, e)
		}},
		{"the cast was undone", func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.undoLast(t, e)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, e := quietFight(t, []string{"Draco"}, "Draco")
			quietWindow(t, a, 1)
			tc.end(t, a, e)
			if n := a.count(t, `SELECT count(*) FROM reaction_windows WHERE status = 'open'`); n != 0 {
				t.Errorf("open windows = %d, want 0", n)
			}
			if n := a.count(t, `SELECT count(*) FROM pending_damages`); n != 0 {
				t.Errorf("pending damages = %d, want 0", n)
			}
		})
	}
}
