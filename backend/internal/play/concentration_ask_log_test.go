package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The log, the undo and the retries of AskConcentrationSave and of the DC its hit points answer. These need the database.

// askedLine is the log's line of an ask that waits, as u reads it, nil when u reads none.
func (a *armed) askedLine(t *testing.T, u *user, e *playv1.Encounter) *playv1.CombatLogEntry {
	t.Helper()
	for _, r := range a.log(t, u, e).GetRounds() {
		for _, en := range r.GetEntries() {
			if strings.HasPrefix(en.GetReactionTextPt(), "Teste de concentração pedido a ") {
				return en
			}
		}
	}
	return nil
}

// reactionEntries are the reaction lines the master reads, latest first.
func (a *armed) reactionEntries(t *testing.T, e *playv1.Encounter) []*playv1.CombatLogEntry {
	t.Helper()
	var out []*playv1.CombatLogEntry
	for _, r := range a.log(t, a.master, e).GetRounds() {
		for _, en := range r.GetEntries() {
			if en.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_REACTION_WINDOW {
				out = append(out, en)
			}
		}
	}
	return out
}

func TestTheLogHasALineForAWaitingAskTheMasterCanUndo(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.closeFight(t)
	a.concentrate(t, "Pensantus", webSpell)
	a.adjustForDC(t, e, "Goblin", newKey(), damageHP(1))
	before := a.log(t, a.master, e).GetUndoableEventId()
	if _, err := a.askConcentration(t, a.master, e, "Pensantus", 10, newKey()); err != nil {
		t.Fatalf("AskConcentrationSave() error = %v", err)
	}
	line := a.askedLine(t, a.master, e)
	if line == nil || line.GetReactionTextPt() != "Teste de concentração pedido a Pensantus." || !line.GetUndoable() || !line.GetHidden() {
		t.Fatalf("the master's line = %v, want the ask, undoable", line)
	}
	if l := a.askedLine(t, a.ana, e); l != nil {
		t.Errorf("Ana reads the line of the ask: %v", l)
	}
	a.mustUndo(t, a.get(t, a.master))
	if a.askedLine(t, a.master, e) != nil {
		t.Error("the line of the ask stays after the undo")
	}
	if got := a.log(t, a.master, e).GetUndoableEventId(); got != before {
		t.Errorf("undoable after the undo = %q, want the action before the ask, %q", got, before)
	}
}

func TestTheAskedLineStaysWithoutUndoOnceTheOwnerAnswers(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.closeFight(t)
	a.concentrate(t, "Pensantus", webSpell)
	if _, err := a.askConcentration(t, a.master, e, "Pensantus", 10, newKey()); err != nil {
		t.Fatalf("AskConcentrationSave() error = %v", err)
	}
	w := a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
	if _, err := a.resolveConcentration(t, a.ana, e, w.GetId(), concentrationFace(20)); err != nil {
		t.Fatalf("ResolveConcentrationSave() error = %v", err)
	}
	entries := a.reactionEntries(t, e)
	if len(entries) != 2 || slices.ContainsFunc(entries, (*playv1.CombatLogEntry).GetUndoable) {
		t.Errorf("the lines = %v, want the ask and its answer, neither undoable", entries)
	}
}

func TestTheLineOfAnAskRolledAtOnceIsUndoable(t *testing.T) {
	t.Parallel()
	for name, face := range map[string]int{"kept": 20, "failed": 1} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newCasters(t)
			e := a.closeFight(t)
			a.concentrate(t, "Goblin", webSpell)
			a.h.roller.queue(face)
			if _, err := a.askConcentration(t, a.master, e, "Goblin", 10, newKey()); err != nil {
				t.Fatalf("AskConcentrationSave() error = %v", err)
			}
			entries := a.reactionEntries(t, e)
			if len(entries) != 1 || !entries[0].GetUndoable() {
				t.Errorf("the lines = %v, want one, undoable", entries)
			}
		})
	}
}

func TestAnAskBeforeTheCombatBeginsOrAfterItEndsIsRefused(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3}, setup: true,
		players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
	})
	a.concentrate(t, "Pensantus", webSpell)
	_, err := a.askConcentration(t, a.master, e, "Pensantus", 10, newKey())
	wantBlockedBy(t, "an ask before the combat begins", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOT_ACTIVE)
	e = a.begin(t, a.get(t, a.master))
	if _, err := a.master.combat.EndEncounter(t.Context(), connect.NewRequest(&playv1.EndEncounterRequest{CampaignId: a.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey()})); err != nil {
		t.Fatalf("EndEncounter() error = %v", err)
	}
	_, err = a.askConcentration(t, a.master, e, "Pensantus", 10, newKey())
	wantBlockedBy(t, "an ask after the combat ended", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ENCOUNTER_ENDED)
}

func TestARetriedHandDamageAnswersTheDCAfterTheConcentrationWasLost(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.closeFight(t)
	a.concentrate(t, "Goblin", webSpell)
	key := newKey()
	first := a.adjustForDC(t, e, "Goblin", key, damageHP(1))
	a.h.roller.queue(1)
	if _, err := a.askConcentration(t, a.master, e, "Goblin", 1, newKey()); err != nil {
		t.Fatalf("AskConcentrationSave() error = %v", err)
	}
	if again := a.adjustForDC(t, e, "Goblin", key, damageHP(1)); first != 10 || again != first {
		t.Errorf("DC %d then %d, want 10 both times", first, again)
	}
}

func TestARetriedTrapDamageWithNoEventToReadWorksTheDCOut(t *testing.T) {
	t.Parallel()
	for name, later := range map[string]bool{"no session": false, "a later session": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, cast := barkedDruid(t)
			id, key := waitingTrapDamage(t, a, a.bri, 24), newKey()
			applyTrap(t, a, id, key)
			a.endSession(t)
			if later {
				a.master.start(t, a.campaignID)
			}
			if res := applyTrap(t, a, id, key); res.GetConcentrationDc() != 12 || res.GetConcentrationCastId() != cast {
				t.Errorf("the retry answers DC %d on %q, want 12 on %q", res.GetConcentrationDc(), res.GetConcentrationCastId(), cast)
			}
			a.endSpellInASession(t, !later, cast)
			if res := applyTrap(t, a, id, key); res.GetConcentrationDc() != 0 || res.GetConcentrationCastId() != "" {
				t.Errorf("after the spell ended the retry answers %d on %q, want none", res.GetConcentrationDc(), res.GetConcentrationCastId())
			}
		})
	}
}

// endSpellInASession ends the spell as its caster, opening a session first when closed says none is.
func (a *armed) endSpellInASession(t *testing.T, closed bool, castID string) {
	t.Helper()
	if closed {
		a.master.start(t, a.campaignID)
	}
	if _, err := a.endSpell(t, a.bia, castID); err != nil {
		t.Fatalf("EndActiveSpell() error = %v", err)
	}
}

// A spell concentrated on only after the damage was applied was not at stake in it: a retry answers none.
func TestARetriedTrapDamageAsksNothingOfASpellCastLater(t *testing.T) {
	t.Parallel()
	a := newBarkSummoners(t)
	id, key := waitingTrapDamage(t, a, a.bri, 24), newKey()
	a.endSession(t)
	if res := applyTrap(t, a, id, key); res.GetConcentrationDc() != 0 {
		t.Fatalf("not concentrating: DC %d, want 0", res.GetConcentrationDc())
	}
	a.master.start(t, a.campaignID)
	a.mustCastOut(t, a.bia, a.bri, barkskinKey, slotOfLevel(2), false, []*charactersv1.Character{a.bri})
	if res := applyTrap(t, a, id, key); res.GetConcentrationDc() != 0 || res.GetConcentrationCastId() != "" {
		t.Errorf("the retry answers DC %d on %q, want none", res.GetConcentrationDc(), res.GetConcentrationCastId())
	}
}
