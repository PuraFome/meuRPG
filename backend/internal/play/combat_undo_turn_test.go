package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master's "Desfazer" takes the end of a turn back: what the end and the next start wrote in the combatants, in their
// states and in the encounter comes back whole (undoWatch), and an end that wrote anything elsewhere is not offered.

// turnsFight is a fight of Toren, Pensantus, Brisa and a Goblin, in this order, with Toren on turn.
func turnsFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmed(t)
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{1},
		players:  map[string]int32{"Toren": 20, "Pensantus": 15, "Brisa": 10},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {8, 3}, "Brisa": {3, 4}},
	})
	return a, e
}

func (a *armed) stateOf(t *testing.T, e *playv1.Encounter, label, kind string) {
	t.Helper()
	a.execSQL(t, `INSERT INTO combatant_states (encounter_id, combatant_id, kind, started_round, amount, ends_round, created_at) VALUES ($1, $2, $3, 1, 2, $4, now())`,
		e.GetId(), a.id(t, label), kind, 10)
}

// effectEnding puts Hold Person, with no save of its own, on the Goblin, to end at the phase of anchor's turn.
func (a *armed) effectEnding(t *testing.T, e *playv1.Encounter, anchor, phase string) {
	t.Helper()
	a.mustAddEffect(t, e, holdPerson, []string{"Goblin"}, a.rounds(t, 1, anchor))
	a.execSQL(t, `UPDATE combatant_states SET ends_combatant_id = $1, ends_phase = $2, ends_round = 1, end_save_ability = NULL, start_save_ability = NULL WHERE kind = 'effect'`,
		a.id(t, anchor), phase)
}

// mustAct takes the dodge for the combatant of that label.
func (a *armed) mustAct(t *testing.T, u *user, e *playv1.Encounter, label string) {
	t.Helper()
	if _, err := a.action(t, u, e, label, "standard:dodge"); err != nil {
		t.Fatalf("TakeAction() error = %v", err)
	}
}

// theEndGoesBack ends the turn as the master under watch, undoes it and requires no difference.
func theEndGoesBack(t *testing.T, a *armed, e *playv1.Encounter, w *undoWatch) {
	t.Helper()
	w.run(t, "the end of the turn", nil, func() {
		if _, err := a.endTurnRaw(t, a.master, e, false); err != nil {
			t.Fatalf("EndTurn() error = %v", err)
		}
	})
}

func TestUndoTurnEnd_EverythingTheTurnWroteComesBack(t *testing.T) {
	t.Parallel()
	for name, setup := range map[string]func(t *testing.T, a *armed, e *playv1.Encounter){
		"a plain turn passed": func(*testing.T, *armed, *playv1.Encounter) {},
		"the last turn of a round": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.passTo(t, e, "Goblin")
		},
		"the reaction, movement, legendary actions and Shield of the one whose turn began": func(t *testing.T, a *armed, _ *playv1.Encounter) {
			t.Helper()
			a.execSQL(t, `UPDATE combatants SET reaction_used = true, movement_used_ft = 20, movement_used_dft = 200, ac_bonus = 5,
				creature_spent = '{"legendary_actions": 2}', action_used = true WHERE id = $1`, a.id(t, "Pensantus"))
		},
		"dodge and reckless ending at the start": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.stateOf(t, e, "Pensantus", stateDodging)
			a.stateOf(t, e, "Pensantus", stateReckless)
		},
		"a rage ended by the master's end": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.stateOf(t, e, "Toren", stateRage)
		},
		"the rage flags": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.stateOf(t, e, "Toren", stateRage)
			a.execSQL(t, `UPDATE combatants SET attacked_hostile = true, took_damage = true WHERE id = $1`, a.id(t, "Toren"))
		},
		"an effect with a condition ending at the end": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.effectEnding(t, e, "Toren", "end_of_turn")
		},
		"a concentration ended by its duration": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.mustAddEffect(t, e, holdPerson, []string{"Brisa"}, all(a.rounds(t, 1, "Toren"), a.by(t, "Goblin")))
			a.execSQL(t, `UPDATE combatant_states SET ends_combatant_id = $1, ends_phase = 'end_of_turn', ends_round = 1, end_save_ability = NULL, start_save_ability = NULL WHERE kind = 'effect'`, a.id(t, "Toren"))
			a.wantWritten(t, `SELECT count(*) FROM combatants WHERE concentration_spell IS NOT NULL`)
		},
		"an effect whose damage fired, ending at the end": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.effectEnding(t, e, "Toren", "end_of_turn")
			a.execSQL(t, `UPDATE combatant_states SET triggers_fired = 1 WHERE kind = 'effect'`)
		},
		"an effect with a condition ending at the start": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.effectEnding(t, e, "Pensantus", "start_of_turn")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := turnsFight(t)
			w := newUndoWatch(t, a)
			setup(t, a, e)
			theEndGoesBack(t, a, e, w)
		})
	}
}

func TestUndoTurnEnd_APartOfASharedTurnAndCommandedCreaturesComeBack(t *testing.T) {
	t.Parallel()
	t.Run("a part of a shared turn", func(t *testing.T) {
		t.Parallel()
		a, e := jointFight(t, false)
		w := newUndoWatch(t, a)
		theEndGoesBack(t, a, e, w)
	})
	t.Run("a turn with a commanded creature", func(t *testing.T) {
		t.Parallel()
		f := newCannoneers(t)
		e := f.fightWithCannon(t)
		w := newUndoWatch(t, f.armed)
		theEndGoesBack(t, f.armed, e, w)
	})
}

// lastEvent is the ID of the session's latest event.
func (a *armed) lastEvent(t *testing.T) (id string) {
	t.Helper()
	if err := a.h.pool.QueryRow(t.Context(), `SELECT id FROM session_events ORDER BY seq DESC LIMIT 1`).Scan(&id); err != nil {
		t.Fatalf("read the last event: %v", err)
	}
	return id
}

// wantEndNotOffered requires that the master is offered no undo and that UndoLastAction refuses one.
func wantEndNotOffered(t *testing.T, a *armed, e *playv1.Encounter) {
	t.Helper()
	if got := a.log(t, a.master, e).GetUndoableEventId(); got != "" {
		t.Errorf("the log offers the undo of %q, want none", got)
	}
	wantEncounterBlocked(t, a.undo(t, a.master, e, a.lastEvent(t)), playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOTHING_TO_UNDO)
}

// wantWritten requires that the query counts a row: the case is the one under test.
func (a *armed) wantWritten(t *testing.T, query string) {
	t.Helper()
	if a.countOf(t, query) == 0 {
		t.Fatalf("nothing matches %q: the case is not the one under test", query)
	}
}

func TestUndoTurnEnd_NotOfferedWhenSomethingElseWasWritten(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]func(t *testing.T) (*armed, *playv1.Encounter, string){
		"a table state ticked": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			r := newStanceRig(t, stanceEffects("2", "dismiss"))
			r.mustToggle(t, stanceName, false)
			e := r.a.passTo(t, r.a.get(t, r.a.master), "Goblin")
			r.a.passTo(t, e, "Toren")
			if got := r.a.vitals(t, r.a.toren).GetActiveStates(); len(got) != 1 || got[0].GetRoundsLeft() != 1 {
				t.Fatalf("states = %v, want one round left", got)
			}
			return r.a, e, `SELECT 1`
		},
		"Heroism's temporary hit points": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			s, e := heroismFight(t, 0)
			if s.pools(t).temp == 0 {
				t.Fatal("Heroism granted nothing")
			}
			return s.armed, e, `SELECT 1`
		},
		"temporary hit points of a creature": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			a := newCasters(t)
			e := a.closeFight(t)
			a.mustAddEffect(t, e, heroismSpell, []string{"Goblin"}, withCaster(t, a, "Pensantus"))
			a.passTo(t, e, "Goblin")
			return a, e, `SELECT count(*) FROM combatants WHERE kind = 'npc' AND hp_temp > 0`
		},
		"a window closed with the dropped damage": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			a, e := mageFight(t)
			a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Mago", d20(9))
			a.mustEndTurnDiscarding(t, e)
			return a, e, `SELECT count(*) FROM reaction_windows WHERE status <> 'open'`
		},
		"exhaustion after a Frenzy": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			a, e := berserkerTable(t, 3, "subclass:berserker")
			if _, err := a.rage(t, e, true); err != nil {
				t.Fatalf("rage: %v", err)
			}
			a.mustEndTurn(t, a.master, e)
			return a, e, `SELECT count(*) FROM session_events WHERE kind = 'exhaustion_changed'`
		},
		"a familiar's sight": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			s := newShapers(t)
			s.nanquim(t)
			e := s.pensantusFirst(t, nil)
			s.mustSight(t, s.ana, s.pens, true)
			e = s.passTo(t, e, "Nanquim")
			s.passTo(t, e, "Pensantus")
			return s.armed, e, `SELECT count(*) FROM session_events WHERE kind = 'familiar_sight' AND payload->>'sight' <> 'start'`
		},
		"a readied action lost": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			a, e := turnsFight(t)
			a.mustReady(t, a.caio, a.readyAttack(t, e))
			a.passTo(t, e, "Goblin")
			a.passTo(t, e, "Toren")
			return a, e, `SELECT count(*) FROM readied_actions WHERE status <> 'ready' AND status <> 'waiting'`
		},
		"an opportunity offer passed over": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			a, e := theatreTable(t)
			mover := current(a.get(t, a.master))
			if _, err := a.offer(t, a.master, e, mover, "Goblin"); err != nil {
				t.Fatalf("OfferOpportunity() error = %v", err)
			}
			a.mustEndTurn(t, a.master, e)
			return a, e, `SELECT count(*) FROM opportunity_offers WHERE state <> 'pending'`
		},
		"a roll mode request closed": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			a, e := turnsFight(t)
			if _, err := a.caio.combat.RequestRollMode(t.Context(), connect.NewRequest(&playv1.RequestRollModeRequest{
				CampaignId: a.campaignID, EncounterId: e.GetId(), AttackerId: a.id(t, "Toren"), IdempotencyKey: newKey(),
				RollMode: playv1.RollMode_ROLL_MODE_ADVANTAGE, AttackKey: battleaxe, TargetId: a.id(t, "Goblin"), Reason: "do alto",
			})); err != nil {
				t.Fatalf("RequestRollMode() error = %v", err)
			}
			a.mustEndTurn(t, a.master, e)
			return a, e, `SELECT count(*) FROM roll_mode_requests WHERE status <> 'open'`
		},
		"a saving throw asked at the end": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			a := newCasters(t)
			e := a.holdTheGoblin(t)
			a.passTo(t, e, "Goblin")
			if _, err := a.endTurnRaw(t, a.master, e, false); err != nil {
				t.Fatalf("EndTurn() error = %v", err)
			}
			return a, e, `SELECT count(*) FROM reaction_windows WHERE status = 'open'`
		},
		"a saving throw asked at the start": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			a, e := turnsFight(t)
			a.effectEnding(t, e, "Goblin", "end_of_turn")
			a.execSQL(t, `UPDATE combatant_states SET combatant_id = $1, ends_round = 5, ends_phase = 'start_of_turn', start_save_ability = 'wisdom', save_dc = 13 WHERE kind = 'effect'`, a.id(t, "Pensantus"))
			a.mustEndTurnRaw(t, e)
			return a, e, `SELECT count(*) FROM reaction_windows WHERE status = 'open'`
		},
		"an effect's damage": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			a, e := turnsFight(t)
			a.effectEnding(t, e, "Goblin", "end_of_turn")
			a.execSQL(t, `UPDATE combatant_states SET combatant_id = $1, ends_round = 5, ends_phase = 'start_of_turn', trigger_dice = '1d4', trigger_damage_type = 'damage-type:fire', trigger_max_triggers = 5 WHERE kind = 'effect'`, a.id(t, "Pensantus"))
			a.mustEndTurnRaw(t, e)
			return a, e, `SELECT count(*) FROM pending_damages`
		},
		"a feature's question at the start": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			m := haloTable(t)
			e, _ := m.haloWindow(t)
			return m.armed, e, `SELECT count(*) FROM reaction_windows WHERE status = 'open'`
		},
		"a Recharge rolled": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			a, e, who := creatureFight(t, true, houndKey, false)
			a.spendByHand(t, who, spentRechargePrefix+fireBreath)
			a.h.roller.queue(6)
			e = a.ownTurnAgain(t, e, who)
			return a, e, `SELECT count(*) FROM session_events WHERE kind = 'recharge_rolled'`
		},
		"an area out of time": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			c := druidCave(t)
			e := c.zoneFight(t)
			c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(18, 7), nil)
			c.execSQL(t, `UPDATE spell_zones SET ends_round = 1`)
			e = c.passTo(t, e, "Goblin")
			c.passTo(t, e, "Toren")
			return c.armed, e, `SELECT count(*) FROM session_events WHERE kind = 'lasting_effect_ended' AND payload->'lasting'->>'reason' = 'duration' AND NOT EXISTS (SELECT 1 FROM spell_zones)`
		},
		"an area that drifted": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			c := zoneCave(t)
			e := c.passTo(t, c.zoneFight(t), "Pensantus")
			c.mustCastArea(t, c.ana, "Pensantus", cloudkillKey, slotOfLevel(5), at(17, 7), nil)
			e = c.passTo(t, e, "Brisa")
			c.passTo(t, e, "Pensantus")
			return c.armed, e, `SELECT count(*) FROM spell_zones WHERE (origin_col, origin_row) <> (17, 7) AND EXISTS (SELECT 1 FROM session_events WHERE kind = '` + eventZoneMoved + `')`
		},
		"an area that caught at the end": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			c := greaseCave(t)
			e := c.passTo(t, c.zoneFight(t), "Pensantus")
			c.mustCastArea(t, c.ana, "Pensantus", greaseKey, slotOfLevel(1), at(17, 7), nil)
			c.put(t, "Ogro", 17, 7)
			e = c.passTo(t, e, "Ogro")
			c.mustEndTurnRaw(t, e)
			return c.armed, e, `SELECT count(*) FROM session_events WHERE kind = '` + eventZoneTriggered + `' AND payload->'lasting'->>'reason' = '` + zoneWhyEnd + `'`
		},
		"an area that caught at the start": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			c := zoneCave(t)
			e := c.zoneFight(t)
			c.castSpiritGuardians(t, 3)
			c.put(t, "Ogro", 6, 7)
			c.passTo(t, e, "Ogro")
			return c.armed, e, `SELECT count(*) FROM pending_damages`
		},
		"a payload over the size budget": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			a, e := turnsFight(t)
			a.effectEnding(t, e, "Toren", "end_of_turn") // forty rows of it make the event too large for its turn to be kept
			a.execSQL(t, `INSERT INTO combatant_states SELECT (jsonb_populate_record(s, jsonb_build_object('id', gen_random_uuid()))).*
				FROM combatant_states s, generate_series(1, 40) WHERE s.kind = 'effect'`)
			a.mustEndTurn(t, a.master, e)
			return a, e, `SELECT count(*) FROM session_events WHERE kind = 'turn_ended'`
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, written := run(t)
			a.wantWritten(t, written)
			wantUnmarkedEnd(t, a)
			wantEndNotOffered(t, a, e)
		})
	}
}

// mustEndTurnRaw is the master's end of the turn, with the saving throws it opens left to wait.
func (a *armed) mustEndTurnRaw(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	if _, err := a.endTurnRaw(t, a.master, e, false); err != nil {
		t.Fatalf("EndTurn() error = %v", err)
	}
}

// wantUnmarkedEnd requires that the latest end of a turn was written without what an undo goes back to.
func wantUnmarkedEnd(t *testing.T, a *armed) {
	t.Helper()
	if n := a.countOf(t, `SELECT count(*) FROM (SELECT payload FROM session_events WHERE kind IN ('turn_ended', 'turn_part_ended') ORDER BY seq DESC LIMIT 1) last WHERE payload ? 'turn'`); n != 0 {
		t.Error("the latest end of a turn kept its mark")
	}
}

// The held question of a player's roll goes with the master's end of the turn.
func TestUndoTurnEnd_NotOfferedWhenAHeldRollWasForgotten(t *testing.T) {
	t.Parallel()
	a, e := brisaFight(t, true)
	a.h.roller.queue(4)
	if _, err := a.attack(t, a.bia, e, "Brisa", maceKey, "Goblin", inAppRoll); err != nil {
		t.Fatalf("the roll that holds: error = %v", err)
	}
	a.wantWritten(t, `SELECT count(*) FROM inspiration_holds`)
	a.mustEndTurn(t, a.master, e)
	wantUnmarkedEnd(t, a)
	wantEndNotOffered(t, a, e)
}

func TestUndoTurnEnd_TheWalk(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]func(t *testing.T){
		"the next creature's action closes it":            theNextActionClosesIt,
		"the next step is the last action of the turn":    theNextStepIsTheLastAction,
		"a damage dropped with the turn is the next step": aDroppedDamageIsTheNextStep,
		"a turn passed by a leaving is not offered":       aTurnPassedByALeaving,
		"a turn passed by a death is not offered":         aTurnPassedByADeath,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run(t)
		})
	}
}

func theNextActionClosesIt(t *testing.T) {
	t.Helper()
	a, e := turnsFight(t)
	a.mustEndTurn(t, a.master, e)
	end := a.log(t, a.master, e).GetUndoableEventId()
	if end == "" {
		t.Fatal("the end of the turn is not offered")
	}
	a.mustAct(t, a.ana, e, "Pensantus")
	if got := a.log(t, a.master, e).GetUndoableEventId(); got == end || got == "" {
		t.Errorf("after the next action the log offers %q, want the action", got)
	}
}

func theNextStepIsTheLastAction(t *testing.T) {
	t.Helper()
	a, e := turnsFight(t)
	a.mustAct(t, a.caio, e, "Toren")
	action := a.log(t, a.master, e).GetUndoableEventId()
	a.mustEndTurn(t, a.caio, e)
	end := a.log(t, a.master, e).GetUndoableEventId()
	if end == "" || end == action {
		t.Fatalf("the log offers %q, want the end of the player's turn", end)
	}
	wantCode(t, "a player's undo", a.undo(t, a.caio, e, end), connect.CodePermissionDenied)
	if got := a.log(t, a.caio, e).GetUndoableEventId(); got != "" {
		t.Errorf("the player is offered %q", got)
	}
	if err := a.undo(t, a.master, e, end); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	if got := a.log(t, a.master, e).GetUndoableEventId(); got != action {
		t.Errorf("after the turn is back the log offers %q, want the action %q", got, action)
	}
}

func aDroppedDamageIsTheNextStep(t *testing.T) {
	t.Helper()
	a, e := turnsFight(t)
	a.h.roller.queue(19)
	a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", inAppRoll)
	a.mustEndTurnDiscarding(t, e)
	if err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId()); err != nil {
		t.Fatalf("UndoLastAction(the end) error = %v", err)
	}
	if got := current(a.get(t, a.master)); got != "Toren" {
		t.Fatalf("current = %q, want Toren", got)
	}
	if n := a.countOf(t, `SELECT count(*) FROM pending_damages WHERE status = 'discarded'`); n != 1 {
		t.Fatalf("discarded damages = %d, want it still dropped", n)
	}
	if err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId()); err != nil {
		t.Fatalf("UndoLastAction(the drop) error = %v", err)
	}
	if n := a.countOf(t, `SELECT count(*) FROM pending_damages WHERE status = 'discarded'`); n != 0 {
		t.Errorf("discarded damages = %d, want the damage waiting again", n)
	}
}

func aTurnPassedByALeaving(t *testing.T) {
	t.Helper()
	a, e := turnsFight(t)
	a.passTo(t, e, "Goblin")
	if err := a.removeAsMaster(t, e, "Goblin"); err != nil {
		t.Fatalf("RemoveCombatant() error = %v", err)
	}
	wantEndNotOffered(t, a, e)
}

func aTurnPassedByADeath(t *testing.T) {
	t.Helper()
	a, e := turnsFight(t)
	a.correct(t, a.toren, hpIs(0))
	a.execSQL(t, `UPDATE combatants SET death_failures = 3 WHERE id = $1`, a.id(t, "Toren"))
	if _, err := a.master.combat.ConfirmDeath(t.Context(), connect.NewRequest(&playv1.ConfirmDeathRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Toren"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("ConfirmDeath() error = %v", err)
	}
	if got := current(a.get(t, a.master)); got == "Toren" {
		t.Fatalf("current = %q: the death did not pass the turn", got)
	}
	wantEndNotOffered(t, a, e)
}
