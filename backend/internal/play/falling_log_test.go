package play

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
)

// The line of the action that made a creature fall prone names it (CombatLogEntry.fell). These tests need the database.

// fellLines are the lines u reads that name who fell, as "KIND labels".
func (a *armed) fellLines(t *testing.T, u *user, e *playv1.Encounter) []string {
	t.Helper()
	var out []string
	for _, round := range a.log(t, u, e).GetRounds() {
		for _, line := range round.GetEntries() {
			if len(line.GetFell()) == 0 {
				continue
			}
			fell := slices.Sorted(slices.Values(line.GetFell()))
			out = append(out, fmt.Sprintf("%s %s", strings.TrimPrefix(line.GetKind().String(), "COMBAT_LOG_KIND_"), strings.Join(fell, ",")))
		}
	}
	return out
}

// wantFell checks what the master and two players, the fallen's owner and another, read.
func (a *armed) wantFell(t *testing.T, e *playv1.Encounter, want ...string) {
	t.Helper()
	for name, u := range map[string]*user{"the master": a.master, "Toren's player": a.caio, "Pensantus's player": a.ana} {
		if got := a.fellLines(t, u, e); !slices.Equal(got, want) {
			t.Errorf("%s reads the falls %q, want %q", name, got, want)
		}
	}
}

func (a *armed) settlePending(t *testing.T, e *playv1.Encounter, id string) {
	t.Helper()
	if _, err := a.settle(t, a.master, e, id, true); err != nil {
		t.Fatalf("apply the damage: %v", err)
	}
}

func TestTheLineOfABlowNamesWhoFell(t *testing.T) {
	t.Parallel()
	r, e := newFallRig(t)
	r.dropToren(t, e)
	r.wantFell(t, e, "ATTACK Toren")
	if err := r.undo(t, r.master, e, lastUndoable(t, r.armed)); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	r.wantFell(t, e)
}

func TestTheLineOfAnAreaSpellNamesEveryoneItMadeFall(t *testing.T) {
	t.Parallel()
	c := newCaveWith(t, 3, []string{sleepSpell})
	e := c.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: c.ogre.GetId()}}, npcRolls: []int{2},
		players: map[string]int32{"Pensantus": 18, "Toren": 10, "Brisa": 5},
		reveal:  []string{"Ogro"},
		at:      map[string][2]int32{"Pensantus": {5, 7}, "Toren": {14, 7}, "Brisa": {15, 7}, "Ogro": {22, 9}},
	})
	c.correct(t, c.toren, hpIs(1))
	c.correct(t, c.bri, hpIs(1))
	c.h.roller.queue(8, 8, 8, 8, 8)
	c.mustCastArea(t, c.ana, "Pensantus", sleepSpell, slotOfLevel(1), at(14, 7), nil, poolInApp)
	c.wantFell(t, e, "SPELL_CAST Brisa,Toren")
}

func TestTheLineOfASpellNamesTheNPCItMadeFall(t *testing.T) {
	t.Parallel()
	r, e := newFallRig(t)
	fallBySleep(t, r, e)
	r.wantFell(t, e, "SPELL_CAST Goblin")
	if err := r.undo(t, r.master, e, lastUndoable(t, r.armed)); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	r.wantFell(t, e)
}

func TestTheLineOfAnAreaOnTheMapNamesWhoFellWhenTheDamageIsAppliedLater(t *testing.T) {
	t.Parallel()
	c := druidCave(t)
	e := c.zoneFight(t)
	c.correct(t, c.pens, hpIs(1))
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(12, 7), nil)
	if _, err := c.endTurnRaw(t, c.master, c.get(t, c.master), false); err != nil { // the wizard's turn starts in the beam
		t.Fatalf("EndTurn() error = %v", err)
	}
	w := c.windowOf(t, c.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil {
		t.Fatal("the wizard's player is not asked the save of the beam")
	}
	if _, err := c.rollEffectSave(t, c.ana, c.get(t, c.master), w.GetId(), effectSaveFace(1)); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	since := c.log(t, c.caio, e).GetLastSeq()
	c.settlePending(t, e, c.firstPending(t))
	c.wantFell(t, e, "EFFECT Pensantus")
	if len(c.logSince(t, c.caio, e, since).GetRounds()) == 0 {
		t.Error("the line of the area does not come again to who had read it")
	}
}

func TestTheLineOfATrapNamesWhoFellWhenItsDamageIsApplied(t *testing.T) {
	t.Parallel()
	r, e := newFallRig(t)
	p := r.trap(t, "Poço", 14, 9, manualTrap, pit("2d6"))
	r.correct(t, r.toren, hpIs(1))
	toren := r.id(t, "Toren")
	if _, err := r.fireRaw(t, p, func(q *playv1.FireTrapRequest) { q.TargetIds = []string{toren} }); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
	r.settlePending(t, e, r.firstPending(t))
	r.wantFell(t, e, "TRAP_TRIGGERED Toren")
}

func TestTheLineOfAnEffectsDamageNamesWhoFell(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.closeFight(t)
	a.correct(t, a.toren, hpIs(1))
	a.mustAddEffect(t, e, "effect:web-fire", []string{"Toren"}, a.rounds(t, 9, "Pensantus"))
	a.turnOf(t, "Pensantus")
	e = a.turnOf(t, "Toren")
	a.settlePending(t, e, a.firstPending(t))
	a.wantFell(t, e, "EFFECT Toren")
}

func TestTheLineOfAnEffectThatGivesUnconsciousNamesWhoFell(t *testing.T) {
	t.Parallel()
	r, e := newFallRig(t)
	r.mustAddEffect(t, e, unconsciousC, []string{"Toren"}, nil)
	r.wantFell(t, e, "EFFECT Toren")
}

// A line that says the condition itself says nothing twice.
func TestALineThatNamesProneDoesNotSayItAgain(t *testing.T) {
	t.Parallel()
	t.Run("a shove", func(t *testing.T) {
		t.Parallel()
		a := newCasters(t)
		c := a.arena(t, arenaPlan{})
		started := c.mustStart(t, c.caio, func(r *playv1.StartContestRequest) {
			a.h.roller.queue(18)
			r.InitiatorId, r.TargetId, r.Purpose = c.id(t, "Toren"), c.id(t, c.hob), playv1.ContestPurpose_CONTEST_PURPOSE_SHOVE
		})
		c.mustRespond(t, a.master, started.GetContest().GetId(), playv1.ContestSkill_CONTEST_SKILL_ATHLETICS, 2)
		c.mustShove(t, c.caio, started.GetContest().GetId(), playv1.ShoveOutcome_SHOVE_OUTCOME_PRONE)
		a.wantProne(t, c.hob, true)
		a.wantFell(t, c.e)
	})
	t.Run("a trap that gives Prone too", func(t *testing.T) {
		t.Parallel()
		r, e := newFallRig(t)
		p := r.trap(t, "Gás", 20, 12, manualTrap, func(s *mapsv1.TrapSpec) {
			s.Effect = &rulesv1.TrapEffect{Conditions: []*rulesv1.TrapCondition{{ConditionKey: unconsciousC}, {ConditionKey: contestrule.CondProne}}}
		})
		toren := r.id(t, "Toren")
		if _, err := r.fireRaw(t, p, func(q *playv1.FireTrapRequest) { q.TargetIds = []string{toren} }); err != nil {
			t.Fatalf("FireTrap() error = %v", err)
		}
		r.wantProne(t, "Toren", true)
		r.wantFell(t, e)
	})
	t.Run("the master's list", func(t *testing.T) {
		t.Parallel()
		r, e := newFallRig(t)
		fallByHand(t, r, e)
		r.wantProne(t, "Goblin", true)
		r.wantFell(t, e)
	})
}

// A hidden creature an area made fall is in the master's copy alone, also after the master reveals it.
func TestTheLineOfAnAreaSpellNamesAHiddenCreatureToTheMasterAlone(t *testing.T) {
	t.Parallel()
	c := newCaveWith(t, 3, []string{sleepSpell})
	e := c.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: c.squire.GetId()}, {CharacterId: c.goblins.GetId()}},
		npcRolls: []int{2, 2},
		players:  map[string]int32{"Pensantus": 18, "Toren": 10, "Brisa": 5},
		reveal:   []string{"Escudeiro"},
		at:       map[string][2]int32{"Pensantus": {5, 7}, "Toren": {3, 7}, "Brisa": {3, 9}, "Escudeiro": {14, 7}, "Goblin": {15, 7}},
	})
	c.h.roller.queue(8, 8, 8, 8, 8)
	c.mustCastArea(t, c.ana, "Pensantus", sleepSpell, slotOfLevel(1), at(14, 7), nil, poolInApp)
	c.wantProne(t, "Goblin", true)
	if got, want := c.fellLines(t, c.master, e), []string{"SPELL_CAST Escudeiro,Goblin"}; !slices.Equal(got, want) {
		t.Errorf("the master reads the falls %q, want %q", got, want)
	}
	check := func(when string) {
		t.Helper()
		for _, u := range []*user{c.caio, c.ana} {
			if got, want := c.fellLines(t, u, e), []string{"SPELL_CAST Escudeiro"}; !slices.Equal(got, want) {
				t.Errorf("%s a player reads the falls %q, want %q", when, got, want)
			}
		}
	}
	check("while it is hidden")
	if _, err := c.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
		CampaignId: c.campaignID, EncounterId: e.GetId(), CombatantId: c.id(t, "Goblin"), IdempotencyKey: newKey(), Hidden: false,
	})); err != nil {
		t.Fatalf("SetCombatantHidden() error = %v", err)
	}
	check("after the reveal")
}

// fellOn are the lines u reads that name who fell, as "source change labels".
func (a *armed) fellOn(t *testing.T, u *user, e *playv1.Encounter) []string {
	t.Helper()
	var out []string
	for _, round := range a.log(t, u, e).GetRounds() {
		for _, line := range round.GetEntries() {
			if fell := slices.Sorted(slices.Values(line.GetFell())); len(fell) > 0 {
				out = append(out, fmt.Sprintf("%s %s %s", line.GetEffect().GetSourceKey(), line.GetEffect().GetChange(), strings.Join(fell, ",")))
			}
		}
	}
	return out
}

// On a map with the fog, the line of an effect on several names who fell among those the viewer reads.
func TestTheLineOfAnEffectNamesWhoFellAmongTheTargetsTheViewerReads(t *testing.T) {
	t.Parallel()
	for name, targets := range map[string][]string{"seen first": {"Escudeiro", "Goblin 1"}, "seen last": {"Goblin 1", "Escudeiro"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFogCave(t)
			f.fightInSeparateTurns(t)
			e := f.get(t, f.master)
			f.mustAddEffect(t, e, unconsciousC, targets, nil)
			for _, u := range []*user{f.ana, f.caio} {
				if got, want := f.fellLines(t, u, e), []string{"EFFECT Escudeiro"}; !slices.Equal(got, want) {
					t.Errorf("a player reads the falls %q, want %q", got, want)
				}
			}
			if got, want := f.fellLines(t, f.master, e), []string{"EFFECT Escudeiro,Goblin 1"}; !slices.Equal(got, want) {
				t.Errorf("the master reads the falls %q, want %q", got, want)
			}
		})
	}
}

// On a map with the fog, the damage the master applies later names a character on the line that opened it.
func TestOnAFogMapTheDamageAppliedLaterNamesWhoFell(t *testing.T) {
	t.Parallel()
	t.Run("an effect's", func(t *testing.T) {
		t.Parallel()
		f := newFogCave(t)
		f.fightInSeparateTurns(t)
		e := f.get(t, f.master)
		f.correct(t, f.toren, hpIs(1))
		f.mustAddEffect(t, e, "effect:web-fire", []string{"Toren"}, f.rounds(t, 9, "Pensantus"))
		f.turnOf(t, "Pensantus")
		e = f.turnOf(t, "Toren")
		f.settlePending(t, e, f.firstPending(t))
		f.wantFell(t, e, "EFFECT Toren")
	})
	t.Run("an area's", func(t *testing.T) {
		t.Parallel()
		c := newFogCaveWith(t, druidCave(t)).cave
		e := c.zoneFight(t)
		c.correct(t, c.pens, hpIs(1))
		c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(12, 7), nil)
		if _, err := c.endTurnRaw(t, c.master, c.get(t, c.master), false); err != nil {
			t.Fatalf("EndTurn() error = %v", err)
		}
		w := c.windowOf(t, c.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
		if w == nil {
			t.Fatal("the wizard's player is not asked the save of the beam")
		}
		if _, err := c.rollEffectSave(t, c.ana, c.get(t, c.master), w.GetId(), effectSaveFace(1)); err != nil {
			t.Fatalf("RollEffectSave() error = %v", err)
		}
		c.settlePending(t, e, c.firstPending(t))
		c.wantFell(t, e, "EFFECT Pensantus")
	})
}

// The fall is on the line of the effect that caused it, not on a line of what the fall ended or left behind.
func TestTheFallIsOnTheLineOfItsCause(t *testing.T) {
	t.Parallel()
	for spell, on := range map[string]string{"spell:bless": "Toren", "spell:haste": "Pensantus"} {
		t.Run(spell, func(t *testing.T) {
			t.Parallel()
			a := newCasters(t)
			e := a.closeFight(t)
			a.mustAddEffect(t, e, spell, []string{on}, func(r *playv1.AddLastingEffectRequest) { r.CasterId = a.id(t, "Pensantus") })
			a.mustAddEffect(t, e, unconsciousC, []string{"Pensantus"}, nil)
			want := []string{unconsciousC + " COMBAT_LOG_EFFECT_CHANGE_ADDED Pensantus"}
			for _, u := range []*user{a.master, a.ana} {
				if got := a.fellOn(t, u, e); !slices.Equal(got, want) {
					t.Errorf("the falls are on %q, want %q", got, want)
				}
			}
		})
	}
}

// A change whose own event is no line gives the fall to the line of its cause.
func TestAChangeWithNoLineOfItsOwnPutsTheFallOnTheLineOfItsCause(t *testing.T) {
	t.Parallel()
	for kind, takes := range map[string]bool{
		eventLastingAdded: true, eventLastingChanged: true, eventLastingSaved: true, eventLastingTriggered: true,
		eventZoneTriggered: true, eventHitRider: true,
		eventLastingEnded: false, eventConditionsSet: false, eventTurnEnded: false, eventExhaustion: false,
	} {
		c := &combatTx{kind: eventTurnEnded, fell: []string{"who"}}
		if got := len(c.takeFall(kind, actionEvent{}).Fell) > 0; got != takes {
			t.Errorf("the line %s takes the fall: %v, want %v", kind, got, takes)
		}
	}
}
