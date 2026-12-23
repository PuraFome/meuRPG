package play

import (
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Hit points the master takes by hand ask no concentration save by themselves: the answer says the DC, and the master asks
// the save with AskConcentrationSave (SRD 5.1, "Concentration"). These need the database.

// captainFight is closeFight with the Capitão Goblin (27 hit points) where the Goblin stands.
func (a *armed) captainFight(t *testing.T) *playv1.Encounter {
	t.Helper()
	return a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.capitao.GetId(), Hidden: new(false)}},
		npcRolls: []int{3},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		at:       map[string][2]int32{"Toren": {3, 3}, "Capitão Goblin": {4, 3}, "Pensantus": {10, 3}, "Brisa": {4, 4}},
	})
}

// askConcentration calls AskConcentrationSave as u.
func (a *armed) askConcentration(t *testing.T, u *user, e *playv1.Encounter, label string, damage int32, key string) (*playv1.AskConcentrationSaveResponse, error) {
	t.Helper()
	res, err := u.combat.AskConcentrationSave(t.Context(), connect.NewRequest(&playv1.AskConcentrationSaveRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, label), Damage: damage, IdempotencyKey: key,
	}))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

// adjustForDC is AdjustCombatantHitPoints as the master, with the whole answer.
func (a *armed) adjustForDC(t *testing.T, e *playv1.Encounter, label, key string, edit func(*playv1.AdjustCombatantHitPointsRequest)) int32 {
	t.Helper()
	req := &playv1.AdjustCombatantHitPointsRequest{CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, label), IdempotencyKey: key}
	edit(req)
	res, err := a.master.combat.AdjustCombatantHitPoints(t.Context(), connect.NewRequest(req))
	if err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	return res.Msg.GetConcentrationDc()
}

func (a *armed) concentratingOn(t *testing.T, label string) string {
	t.Helper()
	return byLabel(t, a.get(t, a.master), label).GetConcentrationSpell()
}

func TestAHandDamageToAConcentratingNPCAnswersTheDC(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.captainFight(t)
	tempHP := func(r *playv1.AdjustCombatantHitPointsRequest) { r.HitPointsTemporary = new(int32(25)) }
	if dc := a.adjustForDC(t, e, "Capitão Goblin", newKey(), tempHP); dc != 0 {
		t.Errorf("temporary hit points of a creature that does not concentrate: DC %d, want 0", dc)
	}
	if dc := a.adjustForDC(t, e, "Capitão Goblin", newKey(), damageHP(1)); dc != 0 {
		t.Errorf("not concentrating: DC %d, want 0", dc)
	}
	a.concentrate(t, "Capitão Goblin", webSpell)
	key := newKey()
	if dc := a.adjustForDC(t, e, "Capitão Goblin", key, damageHP(10)); dc != 10 {
		t.Errorf("10 damage, all on temporary hit points: DC %d, want 10", dc)
	}
	if dc := a.adjustForDC(t, e, "Capitão Goblin", key, damageHP(10)); dc != 10 {
		t.Errorf("the retry: DC %d, want 10", dc)
	}
	if dc := a.adjustForDC(t, e, "Capitão Goblin", newKey(), damageHP(30)); dc != 15 {
		t.Errorf("30 damage: DC %d, want 15", dc)
	}
	for name, edit := range map[string]func(*playv1.AdjustCombatantHitPointsRequest){
		"a heal": healHP(5),
		"a number upwards": func(r *playv1.AdjustCombatantHitPointsRequest) {
			r.Change = &playv1.AdjustCombatantHitPointsRequest_HitPoints{HitPoints: 27}
		},
		"more temporary hit points": tempHP,
		"0 hit points":              damageHP(1000),
	} {
		if dc := a.adjustForDC(t, e, "Capitão Goblin", newKey(), edit); dc != 0 {
			t.Errorf("%s: DC %d, want 0", name, dc)
		}
	}
}

func TestAHandDamageToACharacterInACombatAnswersTheDC(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	a.closeFight(t)
	full := a.vitals(t, a.pens).GetHitPointsCurrent()
	set := func(hp, temp int32) func(*playv1.AdjustCharacterVitalsRequest) {
		return func(r *playv1.AdjustCharacterVitalsRequest) { r.HitPointsCurrent, r.HitPointsTemporary = &hp, &temp }
	}
	if res := a.adjustVitals(t, a.pens, set(full, 25)); res.GetConcentrationDc() != 0 {
		t.Errorf("more temporary hit points: DC %d, want 0", res.GetConcentrationDc())
	}
	a.concentrate(t, "Pensantus", webSpell)
	req := &playv1.AdjustCharacterVitalsRequest{CampaignId: a.campaignID, CharacterId: a.pens.GetId(), IdempotencyKey: newKey(), ExpectedRevision: a.master.revisionOf(t, a.campaignID, a.pens.GetId())}
	set(full, 15)(req)
	for _, try := range []string{"the first call", "the retry"} {
		res, err := a.master.play.AdjustCharacterVitals(t.Context(), connect.NewRequest(req))
		if err != nil {
			t.Fatalf("AdjustCharacterVitals() error = %v", err)
		}
		if res.Msg.GetConcentrationDc() != 10 || res.Msg.GetConcentrationCastId() != "" {
			t.Errorf("%s: DC %d on cast %q, want DC 10 with no cast", try, res.Msg.GetConcentrationDc(), res.Msg.GetConcentrationCastId())
		}
	}
	a.adjustVitals(t, a.pens, set(full, 25))
	if res := a.adjustVitals(t, a.pens, set(full-5, 0)); res.GetConcentrationDc() != 15 {
		t.Errorf("30 taken: DC %d, want 15", res.GetConcentrationDc())
	}
	if res := a.adjustVitals(t, a.pens, set(full, 0)); res.GetConcentrationDc() != 0 {
		t.Errorf("a correction upwards: DC %d, want 0", res.GetConcentrationDc())
	}
	if res := a.adjustVitals(t, a.pens, set(0, 0)); res.GetConcentrationDc() != 0 {
		t.Errorf("0 hit points: DC %d, want 0", res.GetConcentrationDc())
	}
}

func TestARetriedCorrectionOutsideACombatAnswersTheSameDC(t *testing.T) {
	t.Parallel()
	a := newCastingParty(t)
	bless := a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren}).GetCast()
	req := &playv1.AdjustCharacterVitalsRequest{
		CampaignId: a.campaignID, CharacterId: a.bri.GetId(), IdempotencyKey: newKey(),
		ExpectedRevision: a.master.revisionOf(t, a.campaignID, a.bri.GetId()), HitPointsCurrent: new(a.vitals(t, a.bri).GetHitPointsMax() - 6),
	}
	for _, try := range []string{"the first call", "the retry"} {
		res, err := a.master.play.AdjustCharacterVitals(t.Context(), connect.NewRequest(req))
		if err != nil {
			t.Fatalf("AdjustCharacterVitals() error = %v", err)
		}
		if res.Msg.GetConcentrationDc() != 10 || res.Msg.GetConcentrationCastId() != bless.GetId() {
			t.Errorf("%s: %v, want DC 10 on Bless", try, res.Msg)
		}
	}
}

func TestAnAskedSaveOfACharacterWaitsForItsOwnerAndAFailEndsTheSpell(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.closeFight(t)
	_, err := a.askConcentration(t, a.master, e, "Pensantus", 10, newKey())
	wantCode(t, "a save of somebody who does not concentrate", err, connect.CodeFailedPrecondition)
	a.concentrate(t, "Pensantus", webSpell)
	for _, damage := range []int32{0, 10000} {
		_, err = a.askConcentration(t, a.master, e, "Pensantus", damage, newKey())
		wantCode(t, "a damage out of range", err, connect.CodeInvalidArgument)
	}
	_, err = a.askConcentration(t, a.ana, e, "Pensantus", 10, newKey())
	wantCode(t, "a player's call", err, connect.CodePermissionDenied)

	key := newKey()
	res, err := a.askConcentration(t, a.master, e, "Pensantus", 30, key)
	if err != nil {
		t.Fatalf("AskConcentrationSave() error = %v", err)
	}
	if res.GetRoll() != nil || res.Kept != nil {
		t.Errorf("the answer = %v, want no roll: the owner's save waits", res)
	}
	w := a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
	if w == nil || w.GetConcentrationSave().GetDamageTaken() != 30 || w.GetConcentrationSave().GetDc() != 0 {
		t.Fatalf("Pensantus's window = %v, want 30 damage and no DC", w)
	}
	if again, err := a.askConcentration(t, a.master, e, "Pensantus", 30, key); err != nil || again.GetRoll() != nil {
		t.Errorf("the retry = %v, %v, want the same answer", again, err)
	}
	_, err = a.askConcentration(t, a.master, e, "Pensantus", 30, newKey())
	wantBlockedBy(t, "a second ask", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_CONCENTRATION_SAVE_PENDING)

	if _, err := a.resolveConcentration(t, a.ana, e, w.GetId(), concentrationFace(2)); err != nil {
		t.Fatalf("ResolveConcentrationSave() error = %v", err)
	}
	if got := a.concentratingOn(t, "Pensantus"); got != "" {
		t.Errorf("Pensantus concentrates on %q after a failed save", got)
	}
}

// wantRolledAtOnce asks the save of the creature twice with one key and checks both answers hold the roll.
func (a *armed) wantRolledAtOnce(t *testing.T, e *playv1.Encounter, label string, kept bool) {
	t.Helper()
	key := newKey()
	for _, try := range []string{"the first call", "the retry"} {
		res, err := a.askConcentration(t, a.master, e, label, 10, key)
		if err != nil {
			t.Fatalf("AskConcentrationSave() error = %v", err)
		}
		if res.GetRoll() == nil || res.Kept == nil || res.GetKept() != kept {
			t.Errorf("%s = %v, want a roll with kept %v", try, res, kept)
		}
	}
}

func TestAnAskedSaveOfAnNPCRollsAtOnce(t *testing.T) {
	t.Parallel()
	for name, roll := range map[string]struct {
		face int
		kept bool
	}{"kept": {20, true}, "failed": {1, false}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newCasters(t)
			e := a.closeFight(t)
			a.concentrate(t, "Goblin", webSpell)
			a.h.roller.queue(roll.face)
			a.wantRolledAtOnce(t, e, "Goblin", roll.kept)
			if a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE) != nil {
				t.Error("a window waits for a save that was rolled")
			}
			if got := a.concentratingOn(t, "Goblin"); (got != "") != roll.kept {
				t.Errorf("the NPC concentrates on %q, want kept %v", got, roll.kept)
			}
		})
	}
}

func TestAnAskedSaveOfACreatureWithLegendaryResistanceWaitsForTheMaster(t *testing.T) {
	t.Parallel()
	a, e := resistFight(t, "Dragon")
	a.concentrate(t, "Dragon", webSpell)
	res, err := a.askConcentration(t, a.master, e, "Dragon", 10, newKey())
	if err != nil {
		t.Fatalf("AskConcentrationSave() error = %v", err)
	}
	w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
	if res.GetRoll() != nil || w == nil {
		t.Fatalf("the answer = %v with window %v, want the save to wait", res, w)
	}
}

func TestUndoOfAnAskedSaveThatWaitsClosesTheWindow(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.closeFight(t)
	a.concentrate(t, "Pensantus", webSpell)
	if _, err := a.askConcentration(t, a.master, e, "Pensantus", 10, newKey()); err != nil {
		t.Fatalf("AskConcentrationSave() error = %v", err)
	}
	a.mustUndo(t, a.get(t, a.master))
	if w := a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE); w != nil {
		t.Errorf("Pensantus's window after the undo = %v, want none", w)
	}
	if got := a.concentratingOn(t, "Pensantus"); got != webSpell {
		t.Errorf("Pensantus concentrates on %q after the undo, want Web", got)
	}
}

func TestUndoOfAnAskedSaveThatFailedGivesTheConcentrationBack(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.closeFight(t)
	a.concentrate(t, "Goblin", webSpell)
	a.h.roller.queue(1)
	if _, err := a.askConcentration(t, a.master, e, "Goblin", 10, newKey()); err != nil {
		t.Fatalf("AskConcentrationSave() error = %v", err)
	}
	if got := a.concentratingOn(t, "Goblin"); got != "" {
		t.Fatalf("the NPC concentrates on %q after a failed save", got)
	}
	a.mustUndo(t, a.get(t, a.master))
	if got := a.concentratingOn(t, "Goblin"); got != webSpell {
		t.Errorf("the NPC concentrates on %q after the undo, want Web", got)
	}
	if n := concentrationEndedLines(t, a, webSpell); n != 0 {
		t.Errorf("the log still has %d lines of the ended concentration", n)
	}
}

func TestAskConcentrationSaveRefusesTheRequest(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.closeFight(t)
	a.concentrate(t, "Pensantus", webSpell)
	missing := "00000000-0000-4000-8000-000000000000"
	for name, row := range map[string]struct {
		edit func(*playv1.AskConcentrationSaveRequest)
		code connect.Code
	}{
		"a key that is not a UUID":      {func(r *playv1.AskConcentrationSaveRequest) { r.IdempotencyKey = "no" }, connect.CodeInvalidArgument},
		"an encounter that is not one":  {func(r *playv1.AskConcentrationSaveRequest) { r.EncounterId = "no" }, connect.CodeNotFound},
		"a combatant nobody knows":      {func(r *playv1.AskConcentrationSaveRequest) { r.CombatantId = missing }, connect.CodeNotFound},
		"a campaign that is not a UUID": {func(r *playv1.AskConcentrationSaveRequest) { r.CampaignId = "no" }, connect.CodeNotFound},
	} {
		req := &playv1.AskConcentrationSaveRequest{CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Pensantus"), Damage: 1, IdempotencyKey: newKey()}
		row.edit(req)
		_, err := a.master.combat.AskConcentrationSave(t.Context(), connect.NewRequest(req))
		wantCode(t, name, err, row.code)
	}
}

// A hidden creature's asked save is the master's alone: no window, no wait and no line for a player (RN-10).
func TestAnAskedSaveOfAHiddenNPCTellsThePlayersNothing(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.closeFight(t)
	a.concentrate(t, "Goblin", webSpell)
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE combatants SET hidden = true WHERE id = $1`, a.id(t, "Goblin")); err != nil {
		t.Fatalf("hide the Goblin: %v", err)
	}
	// With no fog a player's revision counts every change, the master's private ones too: the ask moves it as far as a hit
	// point correction of the same hidden NPC does.
	start := a.get(t, a.ana).GetRevision()
	a.adjustForDC(t, e, "Goblin", newKey(), damageHP(1))
	before, revision := a.log(t, a.ana, e), a.get(t, a.ana).GetRevision()
	step := revision - start
	streams := a.listen(t)
	a.h.roller.queue(20) // kept: a failed save tells the players what a failed save of a hidden creature's damage tells them
	if _, err := a.askConcentration(t, a.master, e, "Goblin", 10, newKey()); err != nil {
		t.Fatalf("AskConcentrationSave() error = %v", err)
	}
	if after := a.log(t, a.ana, e); !proto.Equal(&playv1.ListCombatLogResponse{Rounds: before.GetRounds()}, &playv1.ListCombatLogResponse{Rounds: after.GetRounds()}) {
		t.Errorf("Ana's log after = %v, want the one before, %v", after.GetRounds(), before.GetRounds())
	}
	if heard := a.heard(t, streams); !strings.Contains(heard, "caio[] ana[] bia[]") {
		t.Errorf("the hints = %s, want none for a player", heard)
	}
	if after := a.log(t, a.ana, e).GetLastSeq(); after != before.GetLastSeq() {
		t.Errorf("Ana's last_seq = %d, want the one before, %d", after, before.GetLastSeq())
	}
	if after := a.get(t, a.ana).GetRevision(); after != revision+step {
		t.Errorf("Ana's revision = %d, want %d, as far as the correction moved it", after, revision+step)
	}
	if view := a.get(t, a.ana); view.GetReactionWait() != nil || len(view.GetReactionWindows()) != 0 {
		t.Errorf("Ana reads a wait or a window: %v", view)
	}
}

// On a map with fog a player's revision counts only what they may see: a hidden creature's asked save does not move it.
func TestAnAskedSaveOfAHiddenNPCOnAFogMapMovesNoRevision(t *testing.T) {
	t.Parallel()
	f := newFogCave(t)
	f.fight(t)
	f.stage(t)
	f.hide(t, "Goblin 2")
	f.concentrate(t, "Goblin 2", webSpell)
	e := f.get(t, f.master)
	before, revision := f.log(t, f.ana, e), f.get(t, f.ana).GetRevision()
	f.h.roller.queue(20)
	if _, err := f.askConcentration(t, f.master, e, "Goblin 2", 10, newKey()); err != nil {
		t.Fatalf("AskConcentrationSave() error = %v", err)
	}
	if after := f.get(t, f.ana).GetRevision(); after != revision {
		t.Errorf("Ana's revision = %d, want the one before, %d", after, revision)
	}
	if after := f.log(t, f.ana, e); !proto.Equal(&playv1.ListCombatLogResponse{Rounds: before.GetRounds()}, &playv1.ListCombatLogResponse{Rounds: after.GetRounds()}) {
		t.Errorf("Ana's log after = %v, want the one before, %v", after.GetRounds(), before.GetRounds())
	}
}
