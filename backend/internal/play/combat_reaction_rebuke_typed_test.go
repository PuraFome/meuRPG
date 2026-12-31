package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	campaignsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaigns/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Where the table rolls its own dice (RN-18), the fire of a player's character's Hellish Rebuke is a damage that waits
// for its typed roll, as any spell damage there. These tests need the database.

// physicalFight is reactorFight with the warlock, at a table that forces physical dice.
func physicalFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a, e := reactorFight(t, pactWarlock)
	a.forceDice(t, campaignsv1.DiceMode_DICE_MODE_PHYSICAL)
	return a, e
}

// saveRebuke casts the warlock's Rebuke on the open window and types the aggressor's d20.
func (a *armed) saveRebuke(t *testing.T, e *playv1.Encounter, window string, face int32) *playv1.HellishRebukeResult {
	t.Helper()
	a.mustAnswer(t, a.ana, e, window, useWith(pactPayment))
	return a.mustAnswer(t, a.master, e, window, typedAnswer(face)).GetResult().GetHellishRebuke()
}

// owedFire is physicalFight with the Goblin's hit, the cast and the save: the fire is still to roll.
func owedFire(t *testing.T, face int32) (*armed, *playv1.Encounter) {
	t.Helper()
	a, e := physicalFight(t)
	a.saveRebuke(t, e, hurtReator(t, a, e).GetId(), face)
	return a, e
}

// theFire is the pending damage of the Rebuke's fire.
func (a *armed) theFire(t *testing.T, e *playv1.Encounter) (id, status string, amount int32) {
	t.Helper()
	if err := a.h.pool.QueryRow(t.Context(), `SELECT id FROM pending_damages WHERE encounter_id = $1 AND attack_key = $2`, e.GetId(), spellHellishRebuke).Scan(&id); err != nil {
		t.Fatalf("find the fire: %v", err)
	}
	status, amount = a.pendingOf(t, id)
	return id, status, amount
}

func (a *armed) wantFire(t *testing.T, e *playv1.Encounter, when, status string, amount int32) {
	t.Helper()
	if _, s, n := a.theFire(t, e); s != status || n != amount {
		t.Errorf("%s: the fire = %s %d, want %s %d", when, s, n, status, amount)
	}
}

// typeFire has u type the sum of the fire's dice.
func (a *armed) typeFire(t *testing.T, u *user, e *playv1.Encounter, sum int32) {
	t.Helper()
	id, _, _ := a.theFire(t, e)
	a.mustDamage(t, u, e, id, typedDamage(sum))
}

func (a *armed) hpOf(t *testing.T, label string) int32 {
	t.Helper()
	return byLabel(t, a.get(t, a.master), label).GetHitPointsCurrent()
}

func TestTheFireOfARebukeIsTypedWhereTheTableRollsItsDice(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		face  int32 // the Goblin's save
		saved bool
		roll  func(t *testing.T, a *armed, e *playv1.Encounter, id string)
		lands int32 // on the Goblin's 7 hit points
	}{
		{"the save failed, the player types", 1, false, func(t *testing.T, a *armed, e *playv1.Encounter, id string) {
			t.Helper()
			a.mustDamage(t, a.ana, e, id, typedDamage(3))
		}, 3},
		{"the save made halves what the player types", 20, true, func(t *testing.T, a *armed, e *playv1.Encounter, id string) {
			t.Helper()
			a.mustDamage(t, a.ana, e, id, typedDamage(9))
		}, 4},
		{"the master types it for the player", 1, false, func(t *testing.T, a *armed, e *playv1.Encounter, id string) {
			t.Helper()
			a.mustDamage(t, a.master, e, id, typedDamage(5))
		}, 5},
		{"the master rolls it in the app for the player", 1, false, func(t *testing.T, a *armed, e *playv1.Encounter, id string) {
			t.Helper()
			a.h.roller.queue(1, 1, 2)
			a.mustDamage(t, a.master, e, id, inAppDamage)
		}, 4},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a, e := physicalFight(t)
			got := a.saveRebuke(t, e, hurtReator(t, a, e).GetId(), tt.face)
			if got.GetSaved() != tt.saved || got.GetDamage() != 0 {
				t.Errorf("the result = %v, want saved %v and no damage yet", got, tt.saved)
			}
			id, _, _ := a.theFire(t, e)
			a.wantFire(t, e, "after the save", pendingAwaitingRoll, 0)
			if hp := a.hpOf(t, "Goblin"); hp != 7 {
				t.Errorf("the Goblin has %d hit points before the roll, want 7", hp)
			}
			_, err := a.damage(t, a.ana, e, id, inAppDamage)
			wantBlockedBy(t, "the app's roll of the fire", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_WRONG_DICE_MODE)
			tt.roll(t, a, e, id)
			a.wantFire(t, e, "after the roll", pendingApplied, tt.lands)
			if hp := a.hpOf(t, "Goblin"); hp != 7-tt.lands {
				t.Errorf("the Goblin has %d hit points, want %d", hp, 7-tt.lands)
			}
		})
	}
}

// rebukeText is the text of the Rebuke's line in u's log, "" when u has none.
func (a *armed) rebukeText(t *testing.T, u *user, e *playv1.Encounter) string {
	t.Helper()
	for _, en := range a.logEntries(t, u, e) {
		if text := en.GetReactionTextPt(); strings.Contains(text, "Repreensão Infernal") {
			return text
		}
	}
	return ""
}

// wantRebukeLines checks the master's line by its end and the players' lines whole.
func (a *armed) wantRebukeLines(t *testing.T, e *playv1.Encounter, when, master, ana, caio string) {
	t.Helper()
	if got := a.rebukeText(t, a.master, e); !strings.HasSuffix(got, master) {
		t.Errorf("%s: the master reads %q, want it to end %q", when, got, master)
	}
	for _, p := range []struct {
		name string
		u    *user
		want string
	}{{"the warlock's player", a.ana, ana}, {"another player", a.caio, caio}} {
		if got := a.rebukeText(t, p.u, e); got != p.want {
			t.Errorf("%s: %s reads %q, want %q", when, p.name, got, p.want)
		}
	}
	if got, want := offeredLines(t, a, a.master, e), []playv1.CombatLogKind{playv1.CombatLogKind_COMBAT_LOG_KIND_REACTION_WINDOW}; !slices.Equal(got, want) {
		t.Errorf("%s: lines offering the undo = %v, want %v", when, got, want)
	}
}

func TestTheLogOfATypedRebukeSaysTheFireOnlyOnceItIsRolled(t *testing.T) {
	t.Parallel()
	const who = "Reator usou Repreensão Infernal contra Goblin: Goblin "
	for _, tt := range []struct {
		name                     string
		face                     int32
		sum                      int32
		owed, typed              string // the end of the master's line
		playersOwed, playersDone string
	}{
		{
			"the save failed", 1, 3, ": falhou.", ": falhou; 3 de fogo.",
			who + "falhou no teste de resistência.", who + "falhou no teste de resistência e sofreu fogo.",
		},
		{
			"the save made", 20, 9, ": passou.", ": passou; 4 de fogo.",
			who + "passou no teste de resistência.", who + "passou no teste de resistência e sofreu metade do fogo.",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a, e := owedFire(t, tt.face)
			a.wantRebukeLines(t, e, "owed", tt.owed, tt.playersOwed, tt.playersOwed)
			a.typeFire(t, a.ana, e, tt.sum)
			a.wantRebukeLines(t, e, "typed", tt.typed, tt.playersDone, tt.playersDone)
		})
	}
}

func TestTheLogOfATypedRebukeKeepsAHiddenAggressorUnnamed(t *testing.T) {
	t.Parallel()
	a, e := physicalFight(t)
	window := hurtReator(t, a, e).GetId()
	a.mustAnswer(t, a.ana, e, window, useWith(pactPayment))
	if _, err := a.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(), Hidden: true,
	})); err != nil {
		t.Fatalf("SetCombatantHidden() error = %v", err)
	}
	a.mustAnswer(t, a.master, e, window, typedAnswer(1))
	const unnamed = "Reator usou Repreensão Infernal."
	check := func(when, master string) {
		t.Helper()
		if got := a.rebukeText(t, a.master, e); !strings.HasSuffix(got, master) {
			t.Errorf("%s: the master reads %q, want it to end %q", when, got, master)
		}
		if got := a.rebukeText(t, a.ana, e); got != unnamed {
			t.Errorf("%s: the warlock's player reads %q, want %q", when, got, unnamed)
		}
		if got := a.rebukeText(t, a.caio, e); got != "" {
			t.Errorf("%s: another player reads %q, want no line", when, got)
		}
	}
	check("owed", ": falhou.")
	a.typeFire(t, a.master, e, 3)
	check("typed", ": falhou; 3 de fogo.")
}

func TestATypedRebukeIsUndoneOnePressAtATime(t *testing.T) {
	t.Parallel()
	concentrating := func(t *testing.T) (*armed, *playv1.Encounter) {
		t.Helper()
		a, e := physicalFight(t)
		a.concentrate(t, "Goblin", webSpell)
		return a, e
	}
	for _, tt := range []struct {
		name  string
		fight func(t *testing.T) (*armed, *playv1.Encounter)
		sum   int32
		done  func(*testing.T, *armed) bool // what the fire did, or the row tests nothing
	}{
		{"the aggressor survives", physicalFight, 3, nil},
		{"the aggressor concentrates and survives", concentrating, 3, func(t *testing.T, a *armed) bool {
			t.Helper()
			return a.windowOf(t, a.master, concentrationSaveKind) != nil
		}},
		{"the aggressor felled, its concentration ended", concentrating, 24, func(t *testing.T, a *armed) bool {
			t.Helper()
			return byLabel(t, a.get(t, a.master), "Goblin").GetDefeated() && a.concentrationAs(t, a.master, "Goblin") == ""
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			typedRebukePressByPress(t, passCase{name: tt.name, fight: tt.fight, strike: rebukeStrikeWith(d20(15))}, tt.sum, tt.done)
		})
	}
}

// typedRebukePressByPress casts the Rebuke, types the save and the fire, and takes it all back one press at a time.
func typedRebukePressByPress(t *testing.T, tt passCase, sum int32, done func(*testing.T, *armed) bool) {
	t.Helper()
	a, e := tt.fight(t)
	w := newUndoWatch(t, a)
	var before []string
	player, window := tt.strike(t, a, e, func() { before = w.picture(t) })
	asked := w.picture(t)
	same := func(when string, want []string) {
		t.Helper()
		if d := withoutClosedSaves(want, w.picture(t)); len(d) != 0 {
			t.Errorf("%s: the difference = %q, want none", when, d)
		}
	}
	var atCast, owed []string
	answer := func() {
		t.Helper()
		a.mustAnswer(t, player, e, window, useWith(pactPayment))
		atCast = w.picture(t)
		a.mustAnswer(t, a.master, e, window, typedAnswer(1))
		owed = w.picture(t)
		a.typeFire(t, a.ana, e, sum)
	}
	answer()
	if done != nil && !done(t, a) {
		t.Error("the fire did not do what the row is about")
	}
	if got := a.log(t, a.master, e).GetUndoStep().GetKind(); got != stepRolled {
		t.Errorf("the step of the typed fire = %v, want %v", got, stepRolled)
	}
	a.undoLast(t, e)
	same("the typed fire taken back", owed)
	a.typeFire(t, a.ana, e, sum)
	a.undoLast(t, e)
	same("the fire typed again and taken back", owed)
	a.undoLast(t, e)
	same("the save taken back", atCast)
	a.undoLast(t, e)
	same("the cast taken back", asked)
	answer()
	for range 3 {
		a.undoLast(t, e)
	}
	same("all of it again and taken back", asked)
	// Then the damage that asked the question.
	a.undoLast(t, e)
	want := undoneWithNoPass(t, tt)
	if got := withoutClosedSaves(before, w.picture(t)); !slices.Equal(acrossFights(got), acrossFights(want)) {
		t.Errorf("after the damage's undo, the difference from before it = %q, want %q", got, want)
	}
}

// ninjaFight is the warlock's fight against a monk of the 7th level, an NPC, who has Evasion.
func ninjaFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = pactWarlock(t, a)
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3, abilities(10, 16, 14, 16, 8), []string{maceKey}, []string{sacredFlame}, nil, []string{cureWounds})
	})
	npc := a.master.fullNPC(t, a.campaignID, "Ninja", "race:human", "class:monk", 7, abilities(10, 16, 14, 10, 14), []string{rapier})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: npc.GetId()}}, npcRolls: []int{3},
		players: map[string]int32{"Toren": 18, "Reator": 10, "Brisa": 1}, reveal: []string{"Ninja"},
		at: map[string][2]int32{"Toren": {3, 3}, "Ninja": {4, 3}, "Reator": {4, 4}, "Brisa": {8, 8}},
	})
	e = a.passTo(t, e, "Ninja")
	return a, e
}

// Evasion: a passed save takes none of the fire, so nothing is owed; a failed one takes half of what is typed.
func TestATypedRebukeAgainstEvasion(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		face  int32
		owed  bool
		lands int32
	}{
		{"the save made owes nothing", 20, false, 0},
		{"the save failed halves what is typed", 1, true, 4},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a, e := ninjaFight(t)
			a.forceDice(t, campaignsv1.DiceMode_DICE_MODE_PHYSICAL)
			hit := a.mustAttack(t, a.master, e, "Ninja", rapier, "Reator", d20(15)).GetPendingDamage()
			a.mustDamage(t, a.master, e, hit.GetId(), typedDamage(3))
			if _, err := a.settle(t, a.master, e, hit.GetId(), true); err != nil {
				t.Fatalf("ApplyPendingDamage() error = %v", err)
			}
			before := a.hpOf(t, "Ninja")
			a.saveRebuke(t, e, a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_HELLISH_REBUKE).GetId(), tt.face)
			_, status, _ := a.theFire(t, e)
			if owed := status == pendingAwaitingRoll; owed != tt.owed {
				t.Fatalf("the fire is %s, want owed %v", status, tt.owed)
			}
			if tt.owed {
				a.typeFire(t, a.ana, e, 9)
			}
			if got := before - a.hpOf(t, "Ninja"); got != tt.lands {
				t.Errorf("the Ninja lost %d hit points, want %d", got, tt.lands)
			}
		})
	}
}

// Where each one chooses and where the app rolls, the fire is rolled at once.
func TestARebukeIsRolledAtOnceWhereTheTableDoesNotForcePhysicalDice(t *testing.T) {
	t.Parallel()
	for name, mode := range map[string]campaignsv1.DiceMode{
		"each player chooses": campaignsv1.DiceMode_DICE_MODE_PLAYERS_CHOOSE,
		"the app rolls":       campaignsv1.DiceMode_DICE_MODE_APP,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := reactorFight(t, pactWarlock)
			a.forceDice(t, mode)
			window := hurtReator(t, a, e).GetId()
			a.h.roller.queue(1, 1, 1)
			if got := a.saveRebuke(t, e, window, 1); got.GetDamage() != 3 {
				t.Errorf("the result = %v, want 3 damage", got)
			}
			a.wantFire(t, e, "after the save", pendingApplied, 3)
			if hp := a.hpOf(t, "Goblin"); hp != 4 {
				t.Errorf("the Goblin has %d hit points, want 4", hp)
			}
		})
	}
}

// An NPC's Rebuke is the master's: the app rolls its fire at a table that forces physical dice too.
func TestAnNPCsRebukeIsRolledAtOnceAtATableThatRollsItsDice(t *testing.T) {
	t.Parallel()
	a, e := rebukeFight(t, "Toren")
	a.forceDice(t, campaignsv1.DiceMode_DICE_MODE_PHYSICAL)
	if got := a.rebukeOn(t, e, "Toren", 5, 3, 3, 3); got.GetDamage() != 9 {
		t.Errorf("the result = %v, want 9 damage", got)
	}
	a.wantFire(t, e, "after the save", pendingRolled, 9)
}

func TestTheEndOfTheWarlocksTurnDropsTheFireStillToRoll(t *testing.T) {
	t.Parallel()
	a, e := owedFire(t, 1)
	a.passTo(t, e, "Reator")
	_, err := a.endTurnRaw(t, a.ana, e, false)
	wantBlockedBy(t, "EndTurn with the fire to roll", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_PENDING_DAMAGE)
	if _, err := a.endTurn(t, a.master, e, true); err != nil {
		t.Fatalf("EndTurn() error = %v", err)
	}
	a.wantFire(t, e, "the turn ended", pendingDiscarded, 0)
	const save = "Reator usou Repreensão Infernal contra Goblin: Goblin falhou no teste de resistência."
	if got := a.rebukeText(t, a.ana, e); got != save {
		t.Errorf("dropped: the player reads %q, want %q", got, save)
	}
	if got := a.rebukeText(t, a.master, e); !strings.HasSuffix(got, ": falhou.") {
		t.Errorf("dropped: the master reads %q, want it to end \": falhou.\"", got)
	}
	// One press takes back the end of the turn, and the drop with it or in a press of its own.
	a.undoLast(t, e)
	if _, status, _ := a.theFire(t, e); status == pendingDiscarded {
		a.undoLast(t, e)
	}
	a.wantFire(t, e, "the end taken back", pendingAwaitingRoll, 0)
	a.typeFire(t, a.ana, e, 3)
	a.wantFire(t, e, "typed", pendingApplied, 3)
}

func TestATypedRebukeCountsOnceInTheHighlights(t *testing.T) {
	t.Parallel()
	a, e := owedFire(t, 1)
	a.typeFire(t, a.ana, e, 3)
	a.endEncounter(t, e) // the highlights are of an ended combat
	lines := categories(a.mustHighlights(t, a.master, e))
	if want := "MOST_DAMAGE 3: Reator"; !slices.Contains(lines, want) {
		t.Errorf("categories = %q, want %q in them", lines, want)
	}
}
