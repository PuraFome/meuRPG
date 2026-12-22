package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Jumping in a combat without a map (SRD 5.1, Jumping): "Saltar" spends the feet
// of a long or high jump, held to the jump's limit. Toren is given the jumps of
// Strength 14: 14 ft long and 5 ft high with a running start, half of each
// standing. These tests need the database (MEURPG_TEST_DATABASE_URL).

var (
	longKind = playv1.JumpKind_JUMP_KIND_LONG
	highKind = playv1.JumpKind_JUMP_KIND_HIGH
)

// jumpTheatre is a combat without a map with Toren (30 ft, on turn) on the jumps
// of Strength 14.
func jumpTheatre(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmed(t)
	e := a.theatreThree(t)
	a.execSQL(t, `UPDATE combatants SET jump_long_dft = 140, jump_high_dft = 50 WHERE id = $1`, a.id(t, "Toren"))
	return a, e
}

// jumpSpend calls SpendMovement for a jump of dft, as u.
func (a *armed) jumpSpend(t *testing.T, u *user, e *playv1.Encounter, label string, kind playv1.JumpKind, dft int32, edit ...func(*playv1.SpendMovementRequest)) (*playv1.SpendMovementResponse, error) {
	t.Helper()
	req := &playv1.SpendMovementRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, label), IdempotencyKey: newKey(), Jump: kind, JumpDft: dft,
	}
	for _, f := range edit {
		f(req)
	}
	res, err := u.combat.SpendMovement(t.Context(), connect.NewRequest(req))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func running(r *playv1.SpendMovementRequest) { r.JumpRunningStart = true }

func landsDifficult(r *playv1.SpendMovementRequest) { r.LandingDifficult = true }

// wantSpent checks what Toren spent and has left, in tenths of a foot.
func wantSpent(t *testing.T, a *armed, used, left int32) {
	t.Helper()
	toren := byLabel(t, a.get(t, a.master), "Toren")
	if toren.GetMovementUsedDft() != used || toren.GetMovementLeftDft() != left {
		t.Errorf("Toren used %d, left %d; want %d and %d", toren.GetMovementUsedDft(), toren.GetMovementLeftDft(), used, left)
	}
}

// jumpCase is a jump of dft refused past limit, then accepted at limit.
type jumpCase struct {
	name    string
	sql     string // an extra change of Toren's row
	kind    playv1.JumpKind
	run     bool
	refused int32
	limit   int32
}

func runJumpLimits(t *testing.T, cases []jumpCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, e := jumpTheatre(t)
			if tc.sql != "" {
				a.execSQL(t, tc.sql, a.id(t, "Toren"))
			}
			edit := func(r *playv1.SpendMovementRequest) { r.JumpRunningStart = tc.run }
			_, err := a.jumpSpend(t, a.caio, e, "Toren", tc.kind, tc.refused, edit)
			b := wantBlockedBy(t, "a jump past the limit", err, reasonTooFar)
			if b.GetJumpLimitDft() != tc.limit || b.GetJumpRunningStart() != tc.run {
				t.Errorf("limit %d, running %v; want %d and %v", b.GetJumpLimitDft(), b.GetJumpRunningStart(), tc.limit, tc.run)
			}
			wantSpent(t, a, 0, 300)
			res, err := a.jumpSpend(t, a.caio, e, "Toren", tc.kind, tc.limit, edit)
			if err != nil {
				t.Fatalf("a jump of %d = %v, want it made", tc.limit, err)
			}
			if res.GetMovementLeftDft() != 300-tc.limit {
				t.Errorf("movement left = %d, want %d", res.GetMovementLeftDft(), 300-tc.limit)
			}
			wantSpent(t, a, tc.limit, 300-tc.limit)
		})
	}
}

// Red: the long and the high jump, running and standing (half of a foot passes:
// the length is in tenths).
func TestAJumpWithoutAMapIsHeldToItsLimit(t *testing.T) {
	t.Parallel()
	runJumpLimits(t, []jumpCase{
		{name: "long running", kind: longKind, run: true, refused: 150, limit: 140},
		{name: "long standing", kind: longKind, refused: 80, limit: 70},
		{name: "long standing of half a foot", sql: `UPDATE combatants SET jump_long_dft = 150 WHERE id = $1`, kind: longKind, refused: 76, limit: 75},
		{name: "high running", kind: highKind, run: true, refused: 51, limit: 50},
		{name: "high standing", kind: highKind, refused: 26, limit: 25},
	})
}

// Red: Step of the Wind doubles both, and Second-Story Work's bonus counts only
// with a running start.
func TestTheFeaturesOfAJumpCountWithoutAMap(t *testing.T) {
	t.Parallel()
	const doubled = `UPDATE combatants SET jump_doubled = true WHERE id = $1`
	const thief = `UPDATE combatants SET jump_long_bonus_dft = 30 WHERE id = $1`
	runJumpLimits(t, []jumpCase{
		{name: "doubled long running", sql: doubled, kind: longKind, run: true, refused: 281, limit: 280},
		{name: "doubled long standing", sql: doubled, kind: longKind, refused: 141, limit: 140},
		{name: "doubled high running", sql: doubled, kind: highKind, run: true, refused: 101, limit: 100},
		{name: "doubled high standing", sql: doubled, kind: highKind, refused: 51, limit: 50},
		{name: "second-story running", sql: thief, kind: longKind, run: true, refused: 171, limit: 170},
		{name: "second-story standing", sql: thief, kind: longKind, refused: 80, limit: 70},
	})
}

// Red: within its limit, a jump past the movement left is too far.
func TestAJumpWithoutAMapPastTheMovementLeftIsTooFar(t *testing.T) {
	t.Parallel()
	a, e := jumpTheatre(t)
	a.mustSpend(t, a.caio, e, "Toren", 20)
	_, err := a.jumpSpend(t, a.caio, e, "Toren", longKind, 140, running)
	if b := wantBlockedBy(t, "a jump past the movement left", err, reasonTooFar); b.GetMissingDft() != 40 {
		t.Errorf("missing = %d, want 40", b.GetMissingDft())
	}
	wantSpent(t, a, 200, 100)
}

// Red: the line of the log, long and high, and the undo giving the movement back.
func TestTheLogAndTheUndoOfAJumpWithoutAMap(t *testing.T) {
	t.Parallel()
	a, e := jumpTheatre(t)
	if _, err := a.jumpSpend(t, a.caio, e, "Toren", longKind, 100, running); err != nil {
		t.Fatalf("the long jump = %v", err)
	}
	for _, u := range []*user{a.master, a.caio} {
		got := lastMove(t, a.log(t, u, e))
		if got.GetJump() != longKind || got.GetDistanceDft() != 100 || got.GetSpentDft() != 100 || !got.GetJumpRunningStart() {
			t.Errorf("the log = %v, want a long jump of 100 with a running start", got)
		}
	}
	a.undoLast(t, e)
	wantSpent(t, a, 0, 300)

	if _, err := a.jumpSpend(t, a.caio, e, "Toren", highKind, 20); err != nil {
		t.Fatalf("the high jump = %v", err)
	}
	for _, u := range []*user{a.master, a.caio} {
		got := lastMove(t, a.log(t, u, e))
		if got.GetJump() != highKind || got.GetJumpHeightDft() != 20 || got.GetJumpRunningStart() {
			t.Errorf("the log = %v, want a high jump of 20 from standing", got)
		}
	}
	a.undoLast(t, e)
	wantSpent(t, a, 0, 300)
}

// Red: a landing in difficult terrain is in the master's log, not the player's.
func TestTheLandingOfAJumpWithoutAMapIsTheMastersToRead(t *testing.T) {
	t.Parallel()
	a, e := jumpTheatre(t)
	if _, err := a.jumpSpend(t, a.caio, e, "Toren", longKind, 100, running, landsDifficult); err != nil {
		t.Fatalf("the jump = %v", err)
	}
	if got := lastMove(t, a.log(t, a.master, e)); !got.GetLandingDifficult() {
		t.Errorf("the master's log = %v, want the landing in difficult terrain", got)
	}
	if got := lastMove(t, a.log(t, a.caio, e)); got.GetJump() != longKind || got.GetLandingDifficult() {
		t.Errorf("the player's log = %v, want the jump and no reminder", got)
	}
}

// Red: the landing mark belongs to a long jump only, and a jump has a length of
// 1 to 1000. distance_ft is filled so that a plain spend would be valid.
func TestAWrongJumpWithoutAMapIsInvalid(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		kind playv1.JumpKind
		dft  int32
		edit []func(*playv1.SpendMovementRequest)
	}{
		"landing of a high jump": {kind: highKind, dft: 20, edit: []func(*playv1.SpendMovementRequest){landsDifficult}},
		"landing with no jump":   {edit: []func(*playv1.SpendMovementRequest){landsDifficult}},
		"a long jump of zero":    {kind: longKind},
		"a high jump of zero":    {kind: highKind},
		"a jump above 1000":      {kind: longKind, dft: 1001},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := jumpTheatre(t)
			tc.edit = append(tc.edit, func(r *playv1.SpendMovementRequest) { r.DistanceFt = 5 })
			_, err := a.jumpSpend(t, a.caio, e, "Toren", tc.kind, tc.dft, tc.edit...)
			wantCode(t, name, err, connect.CodeInvalidArgument)
			wantSpent(t, a, 0, 300)
		})
	}
}

// Red: the master is not held to the jump's limit, and is held to the movement
// left.
func TestTheMastersJumpWithoutAMapIsHeldToTheMovementOnly(t *testing.T) {
	t.Parallel()
	a, e := jumpTheatre(t)
	if _, err := a.jumpSpend(t, a.master, e, "Toren", longKind, 200, running); err != nil {
		t.Fatalf("the master's jump of 20 ft = %v, want it made", err)
	}
	wantSpent(t, a, 200, 100)
	_, err := a.jumpSpend(t, a.master, e, "Toren", longKind, 110, running)
	wantBlockedBy(t, "the master's jump past the movement left", err, reasonTooFar)
}

// Red: a player's prone character does not jump; the master's prone creature does.
func TestAProneCreatureAndAJumpWithoutAMap(t *testing.T) {
	t.Parallel()
	a, e := jumpTheatre(t)
	a.setConditions(t, e, "Toren", "condition:prone")
	for name, kind := range map[string]playv1.JumpKind{"long": longKind, "high": highKind} {
		_, err := a.jumpSpend(t, a.caio, e, "Toren", kind, 20)
		wantBlockedBy(t, "a prone "+name+" jump", err, reasonStandUpFirst)
	}
	wantSpent(t, a, 0, 300)

	a.execSQL(t, `UPDATE combatants SET jump_long_dft = 100 WHERE id = $1`, a.id(t, "Goblin"))
	a.setConditions(t, e, "Goblin", "condition:prone")
	if _, err := a.jumpSpend(t, a.master, e, "Goblin", longKind, 50); err != nil {
		t.Fatalf("the master's jump of a prone creature = %v", err)
	}
	if got := byLabel(t, a.get(t, a.master), "Goblin"); got.GetMovementUsedDft() != 50 {
		t.Errorf("the Goblin used %d, want 50", got.GetMovementUsedDft())
	}
}

// Control: off turn a player does not spend, jump or not. distance_ft is filled
// so that today's plain spend reaches the turn check.
func TestAPlayersJumpOffTurnIsRefusedWithoutAMap(t *testing.T) {
	t.Parallel()
	a, e := jumpTheatre(t)
	_, err := a.jumpSpend(t, a.ana, e, "Pensantus", longKind, 50, func(r *playv1.SpendMovementRequest) { r.DistanceFt = 5 })
	wantBlockedBy(t, "a jump off turn", err, blockedNotYourTurn)
}

// Control: a plain spend is as it was.
func TestAPlainSpendWithoutAMapHasNoJump(t *testing.T) {
	t.Parallel()
	a, e := jumpTheatre(t)
	a.mustSpend(t, a.caio, e, "Toren", 15)
	wantSpent(t, a, 150, 150)
	if got := lastMove(t, a.log(t, a.caio, e)); got.GetJump() != playv1.JumpKind_JUMP_KIND_UNSPECIFIED || got.GetDistanceDft() != 150 || got.GetSpentDft() != 0 {
		t.Errorf("the log = %v, want 150 gone and no other cost named", got)
	}
}
