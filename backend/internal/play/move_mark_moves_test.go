package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// Which movement fires the mark (#868). These tests need the database.

func TestMovementSpentWithoutAMapFiresTheMarkAndAHighJumpDoesNot(t *testing.T) {
	t.Parallel()
	a := markParty(t, 5)
	p := a.markPlan(goblinThenBrisa)
	p.theatre, p.at = true, nil
	e := a.startInOrder(t, p)
	a.markHit(t, a.caio, e, "Toren", "Goblin")
	e = a.passTo(t, e, "Goblin")
	a.execSQL(t, `UPDATE combatants SET jump_long_dft = 140, jump_high_dft = 50 WHERE id = $1`, a.id(t, "Goblin"))
	if _, err := a.jumpSpend(t, a.master, e, "Goblin", highKind, 30); err != nil {
		t.Fatalf("the high jump: %v", err)
	}
	a.wantEffects(t, e, "after the high jump", "Goblin", emberKey, 1)
	a.wantWaiting(t, a.caio, e, "Toren", "after the high jump", 0)
	a.mustSpend(t, a.master, e, "Goblin", 5)
	a.wantEffects(t, e, "after the spend", "Goblin", emberKey, 0)
	a.wantWaiting(t, a.caio, e, "Toren", "after the spend", 1)
	a.undoLast(t, e)
	a.wantEffects(t, e, "after the undo", "Goblin", emberKey, 1)
	a.wantWaiting(t, a.caio, e, "Toren", "after the undo", 0)
}

func TestAReadiedMoveFiresTheMark(t *testing.T) {
	t.Parallel()
	a := markParty(t, 5)
	e := a.startInOrder(t, a.markPlan(goblinThenBrisa))
	a.markHit(t, a.caio, e, "Toren", "Goblin")
	e = a.passTo(t, e, "Goblin")
	a.mustReady(t, a.master, &playv1.ReadyActionRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(),
		TriggerText: readyTrigger, Kind: playv1.ReadiedKind_READIED_KIND_MOVE,
	})
	e = a.mustEndTurn(t, a.master, e)
	a.wantEffects(t, e, "after readying", "Goblin", emberKey, 1) // Brisa's turn now, before the caster's next
	a.mustFire(t, e, "Goblin")
	// The walk that releases the readied move: the master's plain one would only place the token.
	if _, err := a.frozenMove(t, a.master, "Goblin", 5, 3, release); err != nil {
		t.Fatalf("the readied move: %v", err)
	}
	a.wantEffects(t, e, "after the readied move", "Goblin", emberKey, 0)
	a.wantWaiting(t, a.caio, e, "Toren", "after the readied move", 1)
}

func TestALegendaryMoveDoesNotFireTheMark(t *testing.T) {
	t.Parallel()
	a, e, vamp := creatureFightOf(t, markParty(t, 5), false, vampireKey, false)
	e = a.passTo(t, e, "Toren")
	a.put(t, "Toren", 9, 5)
	a.markHit(t, a.caio, e, "Toren", vamp)
	e = a.passTo(t, e, "Pensantus")
	if _, err := a.legendaryMove(t, a.master, e, vamp, "move", 12, 5); err != nil {
		t.Fatalf("legendary move: %v", err)
	}
	a.wantEffects(t, e, "after the legendary move", vamp, emberKey, 1)
	a.wantWaiting(t, a.master, e, "Toren", "after the legendary move", 0)
}

func TestAMountThatCarriesFiresItsOwnMarkNotTheRiders(t *testing.T) {
	t.Parallel()
	a := markParty(t, 5)
	p := a.markPlan(goblinThenBrisa)
	p.npcs = append(p.npcs, &playv1.Participant{CharacterId: a.capitao.GetId()})
	p.npcRolls = []int{6, 3}
	p.reveal = append(p.reveal, "Capitão Goblin")
	p.at["Capitão Goblin"] = [2]int32{3, 4}
	p.at["Brisa"] = [2]int32{8, 8}
	e := a.startInOrder(t, p)
	a.markHit(t, a.caio, e, "Toren", "Goblin")
	a.execSQL(t, `UPDATE combatants SET action_used = false, attacks_made = 0 WHERE id = $1`, a.id(t, "Toren"))
	a.markHit(t, a.caio, e, "Toren", "Capitão Goblin")
	a.execSQL(t, `UPDATE combatants SET mounted_on_id = $1 WHERE id = $2`, a.id(t, "Capitão Goblin"), a.id(t, "Goblin"))
	e = a.passTo(t, e, "Capitão Goblin")
	a.moveTo(t, e, "Capitão Goblin", 3, 6)
	a.wantEffects(t, e, "after the move, the mount", "Capitão Goblin", emberKey, 0)
	a.wantEffects(t, e, "after the move, the rider", "Goblin", emberKey, 1)
	a.wantWaiting(t, a.caio, e, "Toren", "after the move", 1)
}

// A marked rider's dismount spends its movement and leaves its square: it fires. The mount's own mark stays.
func TestADismountFiresTheRidersMark(t *testing.T) {
	t.Parallel()
	a := markParty(t, 5)
	p := a.markPlan(goblinThenBrisa)
	p.npcs = append(p.npcs, &playv1.Participant{CharacterId: a.capitao.GetId()})
	p.npcRolls = []int{6, 3}
	p.reveal = append(p.reveal, "Capitão Goblin")
	p.at["Capitão Goblin"] = [2]int32{3, 4}
	p.at["Brisa"] = [2]int32{8, 8}
	e := a.startInOrder(t, p)
	a.markHit(t, a.caio, e, "Toren", "Goblin")
	a.execSQL(t, `UPDATE combatants SET action_used = false, attacks_made = 0 WHERE id = $1`, a.id(t, "Toren"))
	a.markHit(t, a.caio, e, "Toren", "Capitão Goblin")
	a.execSQL(t, `UPDATE combatants SET mounted_on_id = $1, grid_col = 3, grid_row = 4 WHERE id = $2`, a.id(t, "Capitão Goblin"), a.id(t, "Goblin"))
	e = a.passTo(t, e, "Goblin")
	a.wantEffects(t, e, "before the dismount", "Goblin", emberKey, 1)
	if _, err := a.master.combat.DismountCombatant(t.Context(), connect.NewRequest(&playv1.DismountCombatantRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), RiderId: a.id(t, "Goblin"), Col: 4, Row: 4, IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("DismountCombatant() error = %v", err)
	}
	a.wantEffects(t, e, "after the dismount", "Goblin", emberKey, 0)
	a.wantEffects(t, e, "after the dismount, the mount", "Capitão Goblin", emberKey, 1)
	a.wantWaiting(t, a.caio, e, "Toren", "after the dismount", 1)
	a.undoLast(t, e)
	a.wantEffects(t, e, "after the undo", "Goblin", emberKey, 1)
	a.wantWaiting(t, a.caio, e, "Toren", "after the undo", 0)
}

// Getting on a mount spends the rider's movement and leaves its square: it fires too.
func TestMountingFiresTheRidersMark(t *testing.T) {
	t.Parallel()
	a := markParty(t, 5)
	ogre := a.master.sizedNPC(t, a.campaignID, "Ogro", 59, 11, rulesv1.CreatureSize_CREATURE_SIZE_LARGE)
	p := a.markPlan(goblinThenBrisa)
	p.npcs = append(p.npcs, &playv1.Participant{CharacterId: ogre.GetId()})
	p.npcRolls = []int{6, 2}
	p.reveal = append(p.reveal, "Ogro")
	p.at["Ogro"] = [2]int32{5, 3}
	p.at["Brisa"] = [2]int32{8, 8}
	e := a.startInOrder(t, p)
	a.markHit(t, a.caio, e, "Toren", "Goblin")
	a.execSQL(t, `UPDATE combatants SET mount_kind = 'independent' WHERE id = $1`, a.id(t, "Ogro"))
	e = a.passTo(t, e, "Goblin")
	a.wantEffects(t, e, "before the mount", "Goblin", emberKey, 1)
	if _, err := a.master.combat.MountCombatant(t.Context(), connect.NewRequest(&playv1.MountCombatantRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), RiderId: a.id(t, "Goblin"), MountId: a.id(t, "Ogro"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("MountCombatant() error = %v", err)
	}
	a.wantEffects(t, e, "after the mount", "Goblin", emberKey, 0)
	a.wantWaiting(t, a.caio, e, "Toren", "after the mount", 1)
	a.undoLast(t, e)
	a.wantEffects(t, e, "after the undo", "Goblin", emberKey, 1)
	a.wantWaiting(t, a.caio, e, "Toren", "after the undo", 0)
}

// On a player's character the rolled damage waits for the master's "Aplicar".
func TestTheDamageOfAMarkOnAPlayersCharacterWaitsForApply(t *testing.T) {
	t.Parallel()
	a := markParty(t, 5)
	p := a.markPlan(map[string]int32{"Toren": 19, "Brisa": 18, "Pensantus": 1})
	p.at["Goblin"], p.at["Brisa"] = [2]int32{8, 8}, [2]int32{4, 3}
	e := a.start(t, p)
	hit := a.mustAttack(t, a.caio, e, "Toren", markRow, "Brisa", d20(15)).GetPendingDamage()
	a.mustDamage(t, a.caio, e, hit.GetId(), inAppDamage)
	if _, err := a.settle(t, a.master, e, hit.GetId(), true); err != nil {
		t.Fatalf("ApplyPendingDamage(the hit) error = %v", err)
	}
	a.wantEffects(t, e, "after the hit", "Brisa", emberKey, 1)
	e = a.passTo(t, e, "Brisa")
	a.moveTo(t, e, "Brisa", 5, 3)
	got := a.wantWaiting(t, a.caio, e, "Toren", "after the move", 1)
	before, _, _ := a.hp(t, "Brisa")
	a.mustDamage(t, a.caio, e, got[0].GetId(), typedDamage(5))
	if now, _, _ := a.hp(t, "Brisa"); now != before {
		t.Fatalf("Brisa's hit points = %d before the master applies, want %d", now, before)
	}
	if _, err := a.settle(t, a.master, e, got[0].GetId(), true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	if now, _, _ := a.hp(t, "Brisa"); now != before-5 {
		t.Errorf("Brisa's hit points = %d after the master applies, want %d", now, before-5)
	}
}

// The master's damage of an unseen creature: discarded, or still open when the fight ends.
func TestTheMasterDiscardsTheUnseenDamageOrEndsTheFightWithItOpen(t *testing.T) {
	t.Parallel()
	for _, discard := range []bool{true, false} {
		a, e := markFight(t, true)
		a.moveTo(t, e, "Goblin", 5, 3)
		got := a.wantWaiting(t, a.master, e, "Toren", "after the move", 1)
		if !discard {
			a.endEncounter(t, e)
			continue
		}
		before, _, _ := a.hp(t, "Goblin")
		if _, err := a.settle(t, a.master, e, got[0].GetId(), false); err != nil {
			t.Fatalf("DiscardPendingDamage() error = %v", err)
		}
		if now, _, _ := a.hp(t, "Goblin"); now != before {
			t.Errorf("the goblin's hit points = %d after the discard, want %d", now, before)
		}
		a.wantWaiting(t, a.master, e, "Toren", "after the discard", 0)
	}
}

// The undo of the move with the damage it fired, open and then rolled and undone first, leaves nothing behind.
func TestUndoKindMoveThatFiresAMark(t *testing.T) {
	t.Parallel()
	for name, rolled := range map[string]bool{"the damage open": false, "the damage rolled and undone first": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := markFight(t, false)
			w := newUndoWatch(t, a)
			w.run(t, "a move that fires a mark, "+name, nil, func() {
				a.moveTo(t, e, "Goblin", 5, 3)
				got := a.wantWaiting(t, a.caio, e, "Toren", "after the move", 1)
				if rolled {
					a.mustDamage(t, a.caio, e, got[0].GetId(), typedDamage(5))
					a.mustUndo(t, e)
				}
			})
		})
	}
}
