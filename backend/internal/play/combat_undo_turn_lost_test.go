package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master's "Desfazer" of a turn's end makes the readied action the next start lost ready again.
func TestUndoTurnEnd_ALostReadiedActionIsReadyAgain(t *testing.T) {
	t.Parallel()
	for name, ready := range map[string]func(t *testing.T, a *armed, e *playv1.Encounter){
		"an attack": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.mustReady(t, a.caio, a.readyAttack(t, e))
		},
		"an attack of a hidden creature": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.mustReady(t, a.caio, a.readyAttack(t, e))
			a.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, a.id(t, "Toren"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := turnsFight(t)
			ready(t, a, e)
			e = a.passTo(t, e, "Goblin")
			w := newUndoWatch(t, a)
			before := w.picture(t)
			a.mustEndTurn(t, a.master, e)
			a.wantWritten(t, `SELECT count(*) FROM readied_actions WHERE status = 'lost'`)
			theLastEndGoesBack(t, a, e, w, before)
		})
	}
}

func TestUndoTurnEnd_ALostReadiedSpellIsHeldAgain(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	a.mustReady(t, a.ana, a.readySpell(t, e, "Pensantus", magicMissileSpell, 1, ""))
	w := newUndoWatch(t, a)
	var before []string
	for range 12 {
		before = w.picture(t)
		a.mustEndTurn(t, a.master, e)
		if current(a.get(t, a.master)) == "Pensantus" {
			break
		}
	}
	a.wantWritten(t, `SELECT count(*) FROM readied_actions WHERE status = 'lost'`)
	theLastEndGoesBack(t, a, e, w, before)
}

// fallsAtEndOf puts on label, with 1 hit point, an effect that deals 1d4 of fire as anchor's part of the turn of round 1 ends.
func fallsAtEndOf(t *testing.T, a *armed, e *playv1.Encounter, label, anchor string) {
	t.Helper()
	a.mustAddEffect(t, e, blessKey, []string{label}, a.rounds(t, 1, anchor))
	a.execSQL(t, `UPDATE combatant_states SET ends_combatant_id = $1, ends_phase = 'end_of_turn', ends_round = 1,
		trigger_dice = '1d4', trigger_damage_type = 'damage-type:fire', trigger_max_triggers = 1 WHERE kind = 'effect' AND source_key = $2`, a.id(t, anchor), blessKey)
	a.execSQL(t, `UPDATE combatants SET hp_current = 1 WHERE id = $1`, a.id(t, label))
}

// A creature that falls at an end loses its readied action, and the undo of the end gives it back, a held spell held
// again. The undo of a damage leaves it lost (TestADefeatedReadierLosesTheReadiedAction).
func TestUndoTurnEnd_TheReadiedActionOfWhoFellIsReadyAgain(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]func(t *testing.T) (*armed, *playv1.Encounter, string){
		"a move": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			a, e := turnsFight(t)
			e = a.passTo(t, e, "Goblin")
			a.mustReady(t, a.master, &playv1.ReadyActionRequest{
				CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(),
				TriggerText: readyTrigger, Kind: playv1.ReadiedKind_READIED_KIND_MOVE,
			})
			return a, e, "Goblin"
		},
		"a spell": func(t *testing.T) (*armed, *playv1.Encounter, string) {
			t.Helper()
			a, e := counterFight(t)
			a.mustReady(t, a.master, a.readySpell(t, e, "Mago Sombrio", magicMissileSpell, 1, "Toren"))
			return a, e, "Mago Sombrio"
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, who := run(t)
			fallsAtEndOf(t, a, e, who, who)
			theEndGoesBack(t, a, e, newUndoWatch(t, a))
			a.wantWritten(t, `SELECT count(*) FROM session_events WHERE kind = 'readied_lost' AND payload->'readied'->>'defeated' = 'true'`)
		})
	}
}
