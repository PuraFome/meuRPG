package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A rider's one window that holds nothing, opened by the master's late answer to a kept save, takes a second cause. A cause that holds
// makes the window hold; its answer is then everybody's to read (MEURPG_TEST_DATABASE_URL).

// quietRiderFight is the quiet fight against a hidden vampire that carries a Goblin the players do not see.
func quietRiderFight(t *testing.T, cloudPuts string) (*armed, *cx) {
	t.Helper()
	a, e := quietFightWith(t, vampireKey, cloudPuts, []string{"Draco"}, "Draco")
	a.setHidden(t, e, "Goblin")
	return a, &cx{armed: a, e: a.get(t, a.master)}
}

func (a *armed) seatGoblinOnDraco(t *testing.T) {
	t.Helper()
	a.execSQL(t, `UPDATE combatants SET mounted_on_id = $1 WHERE id = $2`, a.id(t, "Draco"), a.id(t, "Goblin"))
}

// showGoblin lets the players see the rider, which leaves the window as it was opened.
func (a *armed) showGoblin(t *testing.T) {
	t.Helper()
	if _, err := a.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
		CampaignId: a.campaignID, EncounterId: a.get(t, a.master).GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(), Hidden: false,
	})); err != nil {
		t.Fatalf("SetCombatantHidden(Goblin) error = %v", err)
	}
}

// wantWait checks whether the players read that the table waits.
func (a *armed) wantWait(t *testing.T, what string, want bool) {
	t.Helper()
	for _, u := range []*user{a.ana, a.caio, a.bia} {
		if got := a.get(t, u).GetReactionWait(); (got != nil) != want {
			t.Errorf("%s: a player reads the wait %v, want one = %v", what, got, want)
		}
	}
}

// wantSaveHolds checks the one open save of a rider: whether it holds. The API says it of no save of a rider.
func (a *armed) wantSaveHolds(t *testing.T, what string, want bool) {
	t.Helper()
	n := a.count(t, `SELECT count(*) FROM reaction_windows WHERE kind = 'mount_save' AND status = 'open'`)
	quiet := a.count(t, `SELECT count(*) FROM reaction_windows WHERE kind = 'mount_save' AND status = 'open' AND COALESCE((trigger->>'quiet')::bool, false)`)
	if n != 1 || (quiet == 0) != want {
		t.Errorf("%s: %d open saves of which %d hold nothing, want one that holds = %v", what, n, quiet, want)
	}
}

// heardTheCombatChanged runs the write and checks a player's stream heard that the combat changed.
func (a *armed) heardTheCombatChanged(t *testing.T, write func()) {
	t.Helper()
	w := a.ana.watch(t, a.campaignID)
	w.ready(t)
	write()
	if heard := a.streamHeard(t, w); !slices.ContainsFunc(heard, func(ev *playv1.WatchGameSessionResponse) bool { return ev.GetEncounterChanged() != nil }) {
		t.Errorf("the player heard %v, want the combat changed", heard)
	}
}

func TestMountedCombat_ACauseThatHoldsMakesTheRidersQuietSaveHold(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		target  string
		outcome playv1.ShoveOutcome
	}{
		{"the mount pushed", "Draco", playv1.ShoveOutcome_SHOVE_OUTCOME_PUSH},
		{"the rider knocked prone, which changes nothing else of the save", "Goblin", playv1.ShoveOutcome_SHOVE_OUTCOME_PRONE},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, c := quietRiderFight(t, "condition:charmed")
			caster := byLabel(t, a.get(t, a.master), "Pensantus")
			a.put(t, "Draco", caster.GetCol()+1, caster.GetRow())
			a.seatGoblinOnDraco(t)
			a.h.roller.queue(1, 1, 1, 1)
			if _, err := a.cast(t, a.ana, a.get(t, a.master), "Pensantus", thunderwave, slotOfLevel(1), nil, func(r *playv1.CastSpellRequest) {
				r.Area = &playv1.CastSpellRequest_Direction{Direction: toward(1, 0)}
			}); err != nil {
				t.Fatalf("CastSpell() error = %v", err)
			}
			a.mustResist(t, a.windowOf(t, a.master, resistKind)) // the failed save stands: the mount is pushed
			a.showGoblin(t)
			a.wantWait(t, "after the answer", false)
			a.wantSaveHolds(t, "after the answer", false)

			mount := byLabel(t, a.get(t, a.master), "Draco")
			a.passTo(t, a.get(t, a.master), "Toren")
			a.put(t, "Toren", mount.GetCol()-1, mount.GetRow())
			c.refresh(t)
			a.h.roller.queue(18)
			started := c.mustStart(t, a.caio, func(r *playv1.StartContestRequest) {
				r.InitiatorId, r.TargetId, r.Purpose = c.id(t, "Toren"), c.id(t, tc.target), playv1.ContestPurpose_CONTEST_PURPOSE_SHOVE
			})
			view := c.mustRespond(t, a.master, started.GetContest().GetId(), playv1.ContestSkill_CONTEST_SKILL_ATHLETICS, 2).GetContest()
			a.heardTheCombatChanged(t, func() { c.mustShove(t, a.caio, view.GetId(), tc.outcome) })
			a.wantWait(t, "after the second cause", true)
			a.wantSaveHolds(t, "after the second cause", true)

			e := a.get(t, a.master)
			before := len(logEntries(a.log(t, a.ana, e)))
			if _, err := a.master.combat.RollMountSave(t.Context(), connect.NewRequest(&playv1.RollMountSaveRequest{
				CampaignId: a.campaignID, EncounterId: e.GetId(), RiderId: a.id(t, "Goblin"), IdempotencyKey: newKey(),
				Roll: &playv1.RollMountSaveRequest_D20Face{D20Face: 1},
			})); err != nil {
				t.Fatalf("RollMountSave() error = %v", err)
			}
			if got := len(logEntries(a.log(t, a.ana, e))); got <= before {
				t.Errorf("a player's log = %d entries, want more than %d: the answer is everybody's to read", got, before)
			}
		})
	}
}

func TestMountedCombat_ACauseThatHoldsMakesTheRidersQuietDismountHold(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		cause func(t *testing.T, a *armed)
	}{
		{"the mount defeated", func(t *testing.T, a *armed) {
			t.Helper()
			a.heardTheCombatChanged(t, func() {
				if _, err := a.adjustHP(t, a.get(t, a.master), "Draco", damageHP(500)); err != nil {
					t.Fatalf("AdjustCombatantHitPoints(Draco) error = %v", err)
				}
			})
		}},
		{"the mount knocked prone again", func(t *testing.T, a *armed) {
			t.Helper()
			a.askDismount(t, "Goblin", mountCauseMountProne)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, _ := quietRiderFight(t, condProne)
			a.seatGoblinOnDraco(t)
			a.mustResist(t, cloudAt(t, a, 10, 5, 1, 1)) // the failed save stands: the mount falls prone
			a.showGoblin(t)
			a.wantWait(t, "after the answer", false)
			if w := a.windowOf(t, a.master, reactionDismount); w == nil || !w.GetHoldsNothing() {
				t.Fatalf("window = %v, want a dismount that holds nothing", w)
			}

			tc.cause(t, a)
			a.wantWait(t, "after the second cause", true)
			w := a.windowOf(t, a.master, reactionDismount)
			if w == nil || w.GetHoldsNothing() {
				t.Fatalf("window = %v, want a dismount that holds", w)
			}
			e := a.get(t, a.master)
			before := len(logEntries(a.log(t, a.ana, e)))
			a.mustAnswer(t, a.master, e, w.GetId(), passAnswer)
			if got := len(logEntries(a.log(t, a.ana, e))); got <= before {
				t.Errorf("a player's log = %d entries, want more than %d: the answer is everybody's to read", got, before)
			}
		})
	}
}

// The defeat that opened a window is found again after every change: it is no second cause.
func TestMountedCombat_TheDefeatOfAMountIsOneCauseOfItsDismount(t *testing.T) {
	t.Parallel()
	c, _ := defeatedMount(t)
	c.markOpenWindowsQuiet(t)
	c.touchCombat(t)
	if w := c.windowOf(t, c.master, reactionDismount); w == nil || !w.GetHoldsNothing() {
		t.Errorf("window = %v after another change, want one that holds nothing", w)
	}
}
