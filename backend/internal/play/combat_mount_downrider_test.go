package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

var reasonCombatantDown = playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_COMBATANT_DOWN

// downToren puts Toren's character at 0 hit points, as a hit would.
func (c *cave) downToren(t *testing.T) {
	t.Helper()
	if _, err := c.master.play.AdjustCharacterVitals(t.Context(), connect.NewRequest(&playv1.AdjustCharacterVitalsRequest{
		CampaignId: c.campaignID, CharacterId: c.toren.GetId(), IdempotencyKey: newKey(), ExpectedRevision: c.master.revisionOf(t, c.campaignID, c.toren.GetId()), HitPointsCurrent: proto.Int32(0),
	})); err != nil {
		t.Fatalf("AdjustCharacterVitals() error = %v", err)
	}
}

// downRider puts a rider that is already prone at 0 hit points: it gets no new Prone, so it stays on its mount.
func (c *cave) downRider(t *testing.T) {
	t.Helper()
	c.setConditions(t, c.get(t, c.master), "Toren", proneC)
	c.downToren(t)
}

// TestMountedCombat_ADownRiderKeepsItsMountsTurnAndLimit: a rider that was prone already and is at 0 hit points does not take the
// mount out of the pair. The Ogro keeps the rider's initiative and its Dash, Disengage and Dodge limit, its rider's player does not
// move it (COMBATANT_DOWN: a down rider directs nothing) and the master does.
func TestMountedCombat_ADownRiderKeepsItsMountsTurnAndLimit(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.ridden(t)
	before := c.orderNow(t)
	c.downRider(t)
	if got := c.orderNow(t); !slices.Equal(got, before) {
		t.Errorf("order with the rider down = %v, want %v", got, before)
	}
	if got := group(c.get(t, c.master)); got != "Toren,Ogro" {
		t.Errorf("group with the rider down = %q, want Toren,Ogro", got)
	}
	_, err := c.move(t, c.caio, "Ogro", 8, 8)
	wantBlockedBy(t, "the down rider's player moving the mount", err, reasonCombatantDown)
	_, err = c.attack(t, c.master, c.get(t, c.master), "Ogro", "basic:0", "Goblin 1", d20(15))
	wantBlockedBy(t, "an attack of the mount of a down rider", err, reasonMountActionLimited)
	if _, err := c.move(t, c.master, "Ogro", 8, 8); err != nil {
		t.Errorf("the master moving the mount of a down rider = %v, want it moved", err)
	}
	if got := c.rideRowOf(t, "Toren"); got.Col != 8 || got.Row != 8 || got.MountedOn == "" {
		t.Errorf("the down rider after its mount moved = %+v, want carried to (8,8) and still on it", got)
	}
}

// A down rider directs nothing: its player gets COMBATANT_DOWN on the mount's Dash, Disengage and Dodge as on its move, and the master
// still takes them for the mount (it keeps the pair's turn).
func TestMountedCombat_ADownRiderDirectsNoDashDisengageOrDodge(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"standard:dash", "standard:disengage", "standard:dodge"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			c := newCave(t)
			c.ridden(t)
			c.downRider(t)
			enc := c.get(t, c.master)
			_, err := c.action(t, c.caio, enc, "Ogro", key)
			wantBlockedBy(t, "the down rider's player taking "+key+" for the mount", err, reasonCombatantDown)
			if _, err := c.action(t, c.master, enc, "Ogro", key); err != nil {
				t.Errorf("the master taking %s for the mount error = %v, want it taken", key, err)
			}
		})
	}
}

// A down rider's player is refused only the three actions the mount takes (COMBATANT_DOWN); the others stay what they were for any
// mount that carries a rider (MOUNT_ACTION_LIMITED), and the turn options show the three disabled with the same reason.
func TestMountedCombat_TheDownRiderRefusalIsLimitedToTheThreeActions(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.ridden(t)
	c.downRider(t)
	enc := c.get(t, c.master)
	_, err := c.action(t, c.caio, enc, "Ogro", "standard:search")
	wantBlockedBy(t, "the down rider's player taking Search for the mount", err, reasonMountActionLimited)
	opts := c.mustOptions(t, c.caio, enc, "Ogro")
	seen := 0
	for _, a := range opts.GetOptions().GetStandardActions() {
		switch a.GetAction().GetKey() {
		case "standard:dash", "standard:disengage", "standard:dodge":
			seen++
			if a.GetEnabled() || a.GetReason().GetCode() != rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_COMBATANT_DOWN {
				t.Errorf("%s for the down rider's player = enabled %v, reason %v, want disabled with COMBATANT_DOWN", a.GetAction().GetKey(), a.GetEnabled(), a.GetReason())
			}
		}
	}
	if seen != 3 {
		t.Errorf("the options list %d of the three actions, want 3", seen)
	}
}

// A rider that drops to 0 falls prone and off. Thrown by the master's correction on the sheet, which is no action of the combat,
// the fall closes no undo chain: the next attack is taken back and the rider stays off and prone.
func TestMountedCombat_ARiderDroppedByTheSheetIsOffAndTheNextAttackIsUndone(t *testing.T) {
	t.Parallel()
	c := riddenCave(t)
	e := c.passTo(t, c.get(t, c.master), "Goblin 1")
	c.downToren(t)
	c.wantThrown(t)
	c.mustMove(t, c.master, "Goblin 1", 4, 6)
	c.mustAttack(t, c.master, e, "Goblin 1", "basic:0", "Brisa", d20(2))
	if err := c.undo(t, c.master, e, lastUndoable(t, c.armed)); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	c.wantThrown(t)
}

// Dropped by a blow of the combat, the fall is part of the blow's change, and the blow is no action to take back.
func TestMountedCombat_ABlowThatDropsARiderIsNotUndone(t *testing.T) {
	t.Parallel()
	c := riddenCave(t)
	c.correct(t, c.toren, hpIs(1))
	e := c.passTo(t, c.get(t, c.master), "Goblin 1")
	c.mustMove(t, c.master, "Goblin 1", 6, 7)
	id := c.mustAttack(t, c.master, e, "Goblin 1", "basic:0", "Toren", d20(19)).GetPendingDamage().GetId()
	c.mustDamage(t, c.master, e, id, typedDamage(5))
	if _, err := c.settle(t, c.master, e, id, true); err != nil {
		t.Fatalf("apply the blow: %v", err)
	}
	c.wantThrown(t)
	if got := c.log(t, c.master, e).GetUndoableEventId(); got != "" {
		t.Errorf("the log offers %q to undo, want nothing: the blow threw the rider", got)
	}
}

// wantThrown checks Toren is prone and off his mount.
func (c *cave) wantThrown(t *testing.T) {
	t.Helper()
	if got := c.saveRowOf(t, "Toren"); !got.Prone || got.MountedOnID != "" {
		t.Errorf("Toren = %+v, want prone and off the mount", got)
	}
}
