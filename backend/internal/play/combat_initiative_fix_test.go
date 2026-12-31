package play

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dbtest"
)

// The master corrects an initiative in a running combat (#1668). These tests need the database.

const (
	placePassed = playv1.InitiativeCorrection_REASON_PLACE_PASSED
	hadActed    = playv1.InitiativeCorrection_REASON_ACTED
	onTheTurn   = playv1.InitiativeCorrection_REASON_ON_TURN

	corrects      = playv1.InitiativeCorrection_CHANGE_CORRECTS
	sameTotal     = playv1.InitiativeCorrection_CHANGE_SAME
	sameAsWaiting = playv1.InitiativeCorrection_CHANGE_SAME_AS_WAITING
	takesBack     = playv1.InitiativeCorrection_CHANGE_TAKES_BACK
)

// correction is CorrectInitiative as u on the combatant of this id.
func (a *armed) correction(t *testing.T, u *user, id string, edit func(*playv1.CorrectInitiativeRequest)) (*playv1.CorrectInitiativeResponse, error) {
	t.Helper()
	req := &playv1.CorrectInitiativeRequest{CampaignId: a.campaignID, EncounterId: a.get(t, a.master).GetId(), CombatantId: id, IdempotencyKey: newKey()}
	edit(req)
	res, err := u.combat.CorrectInitiative(t.Context(), connect.NewRequest(req))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

// preview is the master's dry run of a new total.
func (a *armed) previewFix(t *testing.T, label string, total int32) *playv1.InitiativeCorrection {
	t.Helper()
	res, err := a.correction(t, a.master, a.id(t, label), func(r *playv1.CorrectInitiativeRequest) { r.Total, r.DryRun = &total, true })
	if err != nil {
		t.Fatalf("CorrectInitiative(%s, %d, dry run) error = %v", label, total, err)
	}
	if res.GetEncounter() != nil {
		t.Errorf("a dry run answers an encounter: %v", res.GetEncounter())
	}
	return res.GetCorrection()
}

// write is the master's write of a total with the answer he confirmed.
func (a *armed) write(t *testing.T, label string, total int32, expected *playv1.InitiativeCorrection) (*playv1.CorrectInitiativeResponse, error) {
	t.Helper()
	return a.correction(t, a.master, a.id(t, label), func(r *playv1.CorrectInitiativeRequest) { r.Total, r.Expected = &total, expected })
}

// fix is the dry run and the write of a new total, and returns what was confirmed.
func (a *armed) fix(t *testing.T, label string, total int32) *playv1.InitiativeCorrection {
	t.Helper()
	answer := a.previewFix(t, label, total)
	res, err := a.write(t, label, total, answer)
	if err != nil {
		t.Fatalf("CorrectInitiative(%s, %d) error = %v", label, total, err)
	}
	if !proto.Equal(res.GetCorrection(), answer) || res.GetEncounter() == nil {
		t.Errorf("CorrectInitiative(%s, %d) = %v, want the answer of the dry run and the encounter", label, total, res)
	}
	return answer
}

func (a *armed) takeBack(t *testing.T, label string) (*playv1.CorrectInitiativeResponse, error) {
	t.Helper()
	return a.correction(t, a.master, a.id(t, label), func(*playv1.CorrectInitiativeRequest) {})
}

// totals is a running fight with Toren 21, Brisa 15, Pensantus 12, Goblin 9 and Capitão Goblin 5.
func totals(t *testing.T) *armed {
	t.Helper()
	a := newArmed(t)
	a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.capitao.GetId(), Hidden: new(false)}, {CharacterId: a.goblin.GetId()}},
		npcRolls: []int{5, 9},
		players:  map[string]int32{"Toren": 19, "Brisa": 12, "Pensantus": 10},
		reveal:   []string{"Goblin"},
	})
	return a
}

// turnTo passes turns until this group is on turn in this round or a later one.
func (a *armed) turnTo(t *testing.T, round int32, label string) {
	t.Helper()
	for range 40 {
		e := a.get(t, a.master)
		if e.GetRound() >= round && group(e) == label {
			return
		}
		a.pass(t)
	}
	t.Fatalf("the turn never reached %s in round %d", label, round)
}

// turns passes n turns and lists who is on turn after each, as "round:group".
func (a *armed) turns(t *testing.T, n int) []string {
	t.Helper()
	var out []string
	for range n {
		e := a.pass(t)
		out = append(out, fmt.Sprintf("%d:%s", e.GetRound(), group(e)))
	}
	return out
}

func orderOf(labelsNow []string) string { return strings.Join(labelsNow, ",") }

func (a *armed) masterOrder(t *testing.T) string {
	t.Helper()
	return orderOf(labels(a.get(t, a.master)))
}

// wantAnswer compares a correction with the wanted one; after and before are labels.
func (a *armed) wantAnswer(t *testing.T, got, want *playv1.InitiativeCorrection, after, before string, shares ...string) {
	t.Helper()
	want = proto.Clone(want).(*playv1.InitiativeCorrection)
	want.Together = 1
	if after != "" {
		want.AfterId = a.id(t, after)
	}
	if before != "" {
		want.BeforeId = a.id(t, before)
	}
	for _, l := range shares {
		want.SharesIds = append(want.SharesIds, a.id(t, l))
	}
	if !proto.Equal(got, want) {
		t.Errorf("the correction = %v, want %v", got, want)
	}
}

func TestCorrectInitiativeThatCrossesTheTurnWaitsForTheRound(t *testing.T) {
	t.Parallel()
	a := totals(t)
	a.turnTo(t, 2, "Pensantus")
	before := a.masterOrder(t)

	got := a.previewFix(t, "Goblin", 19)
	a.wantAnswer(t, got, &playv1.InitiativeCorrection{FromRound: 3, Reason: placePassed, Change: corrects}, "Toren", "Brisa")
	a.fix(t, "Goblin", 19)

	goblin := byLabel(t, a.get(t, a.master), "Goblin")
	if goblin.GetInitiative() != 9 || goblin.GetInitiativeNext() != 19 || goblin.GetInitiativeNextRound() != 3 {
		t.Errorf("the Goblin = %v, want 9, waiting 19 from round 3", goblin)
	}
	if now := a.masterOrder(t); now != before {
		t.Errorf("the order of round 2 = %s, want %s", now, before)
	}
	want := []string{
		"2:Goblin", "2:Capitão Goblin",
		"3:Toren", "3:Goblin", "3:Brisa", "3:Pensantus", "3:Capitão Goblin", "4:Toren",
	}
	if got := a.turns(t, len(want)); !slices.Equal(got, want) {
		t.Errorf("the turns = %v, want %v", got, want)
	}
}

func TestCorrectInitiativeOnTheSameSideOfTheTurnIsWorthAtOnce(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, turn, label string
		total             int32
		want              *playv1.InitiativeCorrection
		after, before     string
		order             string
	}{
		{
			"after the turn with both", "Toren", "Goblin", 13,
			&playv1.InitiativeCorrection{Change: corrects},
			"Brisa", "Pensantus", "Toren,Brisa,Goblin,Pensantus,Capitão Goblin",
		},
		{
			"before the turn with both", "Pensantus", "Toren", 17,
			&playv1.InitiativeCorrection{Change: corrects, Acted: true},
			"", "Brisa", "Toren,Brisa,Pensantus,Goblin,Capitão Goblin",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := totals(t)
			a.turnTo(t, 2, tc.turn)
			a.wantAnswer(t, a.fix(t, tc.label, tc.total), tc.want, tc.after, tc.before)
			c := byLabel(t, a.get(t, a.master), tc.label)
			if c.GetInitiative() != tc.total || c.InitiativeNext != nil {
				t.Errorf("%s = %v, want %d and nothing waiting", tc.label, c, tc.total)
			}
			if got := a.masterOrder(t); got != tc.order {
				t.Errorf("order = %s, want %s", got, tc.order)
			}
			a.wantOnTurn(t, "after the correction", 2, tc.turn)
		})
	}
}

func TestCorrectInitiativeWaitingReasons(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, label   string
		total         int32
		want          *playv1.InitiativeCorrection
		after, before string
		shares        []string
	}{
		{"it acted", "Toren", 11, &playv1.InitiativeCorrection{FromRound: 3, Reason: hadActed, Acted: true, Change: corrects}, "Pensantus", "Goblin", nil},
		{"it is on turn", "Pensantus", 18, &playv1.InitiativeCorrection{FromRound: 3, Reason: onTheTurn, Change: corrects}, "Toren", "Brisa", nil},
		{"the turn's total", "Goblin", 12, &playv1.InitiativeCorrection{FromRound: 3, Reason: placePassed, Change: corrects}, "Pensantus", "Capitão Goblin", []string{"Pensantus"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := totals(t)
			a.turnTo(t, 2, "Pensantus")
			a.wantAnswer(t, a.fix(t, tc.label, tc.total), tc.want, tc.after, tc.before, tc.shares...)
			if got := byLabel(t, a.get(t, a.master), tc.label).GetInitiativeNext(); got != tc.total {
				t.Errorf("initiative_next = %d, want %d", got, tc.total)
			}
			if len(tc.shares) > 0 {
				a.turnTo(t, 3, "Pensantus,"+tc.label)
				a.wantOnTurn(t, "the joint turn", 3, "Pensantus,"+tc.label)
			}
		})
	}
}

func TestCorrectInitiativeSameWaitingAndTakenBack(t *testing.T) {
	t.Parallel()
	a := totals(t)
	a.turnTo(t, 2, "Pensantus")
	wantChange := func(total int32, want playv1.InitiativeCorrection_Change, refused bool) {
		t.Helper()
		got := a.previewFix(t, "Goblin", total)
		if got.GetChange() != want {
			t.Errorf("dry run of %d: change = %v, want %v", total, got.GetChange(), want)
		}
		if refused {
			_, err := a.write(t, "Goblin", total, got)
			wantCode(t, "CorrectInitiative(the same total)", err, connect.CodeInvalidArgument)
		}
	}
	wantChange(9, sameTotal, true)
	_, err := a.takeBack(t, "Goblin")
	wantCode(t, "CorrectInitiative(nothing to take back)", err, connect.CodeAborted)

	a.fix(t, "Goblin", 19)
	wantChange(19, sameAsWaiting, true)
	wantChange(9, takesBack, false)
	res, err := a.takeBack(t, "Goblin")
	if err != nil {
		t.Fatalf("CorrectInitiative(take back) error = %v", err)
	}
	if res.GetCorrection().GetChange() != takesBack || byLabel(t, res.GetEncounter(), "Goblin").InitiativeNext != nil {
		t.Errorf("after the take back = %v", res)
	}
	a.fix(t, "Goblin", 19)
	a.fix(t, "Goblin", 9) // the total of now, with the answer of the dry run, takes it back too
	if got := byLabel(t, a.get(t, a.master), "Goblin"); got.InitiativeNext != nil || got.GetInitiative() != 9 {
		t.Errorf("the Goblin = %v, want 9 and nothing waiting", got)
	}
}

func TestCorrectInitiativeADryRunWritesNothingAndAStaleAnswerIsRefused(t *testing.T) {
	t.Parallel()
	a := totals(t)
	a.turnTo(t, 2, "Pensantus")
	e := a.get(t, a.master)
	log := a.log(t, a.master, e)
	answer := a.previewFix(t, "Goblin", 19)
	if now := a.get(t, a.master); !proto.Equal(now, e) {
		t.Errorf("a dry run changed the combat:\n%v\nwant\n%v", now, e)
	}
	if now := a.log(t, a.master, e); !proto.Equal(now, log) {
		t.Errorf("a dry run changed the log:\n%v\nwant\n%v", now, log)
	}

	a.pass(t) // the Goblin is on turn now: the answer is another one
	after := a.get(t, a.master)
	_, err := a.write(t, "Goblin", 19, answer)
	wantCode(t, "CorrectInitiative(a stale answer)", err, connect.CodeAborted)
	if now := a.get(t, a.master); !proto.Equal(now, after) {
		t.Errorf("a refused write changed the combat: %v", now)
	}
}

func TestCorrectInitiativeRefusals(t *testing.T) {
	t.Parallel()
	a := totals(t)
	goblin := a.id(t, "Goblin")
	for _, total := range []int32{0, 100} {
		_, err := a.correction(t, a.master, goblin, func(r *playv1.CorrectInitiativeRequest) { r.Total, r.DryRun = &total, true })
		wantCode(t, "CorrectInitiative(out of range)", err, connect.CodeInvalidArgument)
	}
	_, err := a.correction(t, a.caio, a.id(t, "Toren"), func(r *playv1.CorrectInitiativeRequest) { r.Total, r.DryRun = new(int32(10)), true })
	wantCode(t, "CorrectInitiative(a player)", err, connect.CodePermissionDenied)

	if _, err := a.master.combat.EndEncounter(t.Context(), connect.NewRequest(&playv1.EndEncounterRequest{
		CampaignId: a.campaignID, EncounterId: a.get(t, a.master).GetId(), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("EndEncounter() error = %v", err)
	}
	_, err = a.correction(t, a.master, goblin, func(r *playv1.CorrectInitiativeRequest) { r.Total, r.DryRun = new(int32(10)), true })
	wantEncounterBlocked(t, err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ENCOUNTER_ENDED)
}

func TestCorrectInitiativeBeforeTheFightRunsIsRefused(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	a.start(t, plan{npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{5}, players: map[string]int32{"Toren": 19}, setup: true})
	_, err := a.correction(t, a.master, a.id(t, "Toren"), func(r *playv1.CorrectInitiativeRequest) { r.Total, r.DryRun = new(int32(10)), true })
	wantEncounterBlocked(t, err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOT_ACTIVE)
}

// wantNotCorrectable fails unless the combatant takes no correction and the app is told so.
func (a *armed) wantNotCorrectable(t *testing.T, id string) {
	t.Helper()
	for _, c := range a.get(t, a.master).GetCombatants() {
		if c.GetId() == id && c.GetCanCorrectInitiative() {
			t.Errorf("%s: can_correct_initiative = true", c.GetLabel())
		}
	}
	_, err := a.correction(t, a.master, id, func(r *playv1.CorrectInitiativeRequest) { r.Total, r.DryRun = new(int32(17)), true })
	wantCode(t, "CorrectInitiative(not correctable)", err, connect.CodeInvalidArgument)
}

func TestCorrectInitiativeOfADefeatedNPCIsRefused(t *testing.T) {
	t.Parallel()
	a := totals(t)
	if !byLabel(t, a.get(t, a.master), "Goblin").GetCanCorrectInitiative() {
		t.Error("the Goblin: can_correct_initiative = false")
	}
	if _, err := a.adjustHP(t, a.get(t, a.master), "Goblin", damageHP(100)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	a.wantNotCorrectable(t, a.id(t, "Goblin"))
}

func TestCorrectInitiativeOfACommandedCreatureIsRefusedAndItFollowsItsOwner(t *testing.T) {
	t.Parallel()
	f := newCannoneers(t)
	f.fightWithCannon(t)
	cannon := f.cannonOf(t, f.master)
	f.wantNotCorrectable(t, cannon.GetId())

	f.fix(t, cannonOwner, 30) // the owner is on turn: it waits
	for f.get(t, f.master).GetRound() < 2 {
		f.pass(t)
	}
	for _, id := range []string{cannon.GetId(), f.id(t, cannonOwner)} {
		total, face := f.storedInitiative(t, id)
		if total != 30 || face == 0 {
			t.Errorf("%s: stored %d (d20 %d), want the owner's 30 and the d20 kept", id, total, face)
		}
	}
	for _, u := range []*user{f.master, f.ana} {
		if c := f.cannonOf(t, u); c.InitiativeFace != nil || c.Initiative != nil {
			t.Errorf("the cannon = %v, want no total and no d20: a commanded creature shows none of its own", c)
		}
	}
}

// storedInitiative is the total and the d20 the row has, 0 for none.
func (a *armed) storedInitiative(t *testing.T, id string) (total, face int32) {
	t.Helper()
	if err := a.h.pool.QueryRow(t.Context(),
		`SELECT COALESCE(initiative, 0), COALESCE(initiative_face, 0) FROM combatants WHERE id = $1`, id,
	).Scan(&total, &face); err != nil {
		t.Fatalf("read the initiative: %v", err)
	}
	return total, face
}

func TestCorrectInitiativeThatWaitsKeepsTheD20Read(t *testing.T) {
	t.Parallel()
	a := totals(t)
	a.turnTo(t, 2, "Pensantus")
	a.fix(t, "Pensantus", 18) // the first correction, and it is on turn: it waits
	for _, u := range []*user{a.master, a.ana} {
		if c := byLabel(t, a.get(t, u), "Pensantus"); c.GetInitiativeFace() != 10 || !c.GetInitiativeCorrected() {
			t.Errorf("Pensantus = %v, want the d20 10 and the notice", c)
		}
	}
}

func TestCorrectInitiativeOfARiddenMountIsRefusedAndItFollowsItsRider(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.fight(t)
	c.steed(t)
	c.mustMount(t, c.caio, "Toren", "Ogro")
	c.wantNotCorrectable(t, c.id(t, "Ogro"))

	c.fix(t, "Toren", 30)
	c.turnTo(t, 2, "Toren,Ogro")
	if got := c.joinRowOf(t, "Ogro"); got.Initiative == nil || *got.Initiative != 30 {
		t.Errorf("the Ogro = %v, want its rider's total 30", got)
	}
}

func TestCorrectInitiativeWaitingOnAMountThatIsRiddenComesBackAtTheDismount(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.fight(t)
	c.steed(t)
	c.fix(t, "Ogro", 30) // before Toren, who is on turn: it waits
	c.mustMount(t, c.caio, "Toren", "Ogro")
	c.turnTo(t, 2, "Toren,Ogro")
	if _, err := c.dismountAs(t, c.caio, "Toren", 6, 7); err != nil {
		t.Fatalf("DismountCombatant() error = %v", err)
	}
	if got := c.joinRowOf(t, "Ogro"); got.Initiative == nil || *got.Initiative != 30 || got.Prior != "" {
		t.Errorf("the Ogro = %v, want the corrected total 30 back", got)
	}
}

func TestCorrectInitiativeMovesTheCreaturesOfOneSummonTogether(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	e := a.toSalvia(t, a.summonersFight(t))
	res, err := a.cast(t, a.bia, e, "Sálvia", conjureAnimals, slotOfLevel(3), nil, func(r *playv1.CastSpellRequest) {
		r.Roll = &playv1.CastSpellRequest_D20Face{D20Face: 8}
		r.Summon = &playv1.SummonChoice{Option: 2, CreatureKeys: []string{"monster:ape", "monster:ape", "monster:ape", "monster:ape"}}
	})
	if err != nil {
		t.Fatalf("CastSpell(conjure animals) error = %v", err)
	}
	ids := res.GetSummonedCombatantIds()
	answer, err := a.correction(t, a.master, ids[0], func(r *playv1.CorrectInitiativeRequest) { r.Total, r.DryRun = new(int32(40)), true })
	if err != nil {
		t.Fatalf("CorrectInitiative(dry run) error = %v", err)
	}
	if got := answer.GetCorrection().GetTogether(); got != 4 {
		t.Errorf("together = %d, want 4", got)
	}
	if _, err := a.correction(t, a.master, ids[0], func(r *playv1.CorrectInitiativeRequest) {
		r.Total, r.Expected = new(int32(40)), answer.GetCorrection()
	}); err != nil {
		t.Fatalf("CorrectInitiative() error = %v", err)
	}
	for _, c := range a.get(t, a.master).GetCombatants() {
		if slices.Contains(ids, c.GetId()) && c.GetInitiative() != 40 && c.GetInitiativeNext() != 40 {
			t.Errorf("%s = %v, want 40 or 40 waiting", c.GetLabel(), c)
		}
	}
}

func TestCorrectInitiativeWaitingAndTheLastOfTheOrderLeaving(t *testing.T) {
	t.Parallel()
	a := totals(t)
	a.turnTo(t, 2, "Capitão Goblin")
	a.fix(t, "Goblin", 3) // it acted: it waits
	if _, err := a.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
		CampaignId: a.campaignID, EncounterId: a.get(t, a.master).GetId(), CombatantId: a.id(t, "Capitão Goblin"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveCombatant() error = %v", err)
	}
	a.wantOnTurn(t, "the round changed", 3, "Toren")
	if got := a.masterOrder(t); got != "Toren,Brisa,Pensantus,Goblin" {
		t.Errorf("order = %s", got)
	}
	if g := byLabel(t, a.get(t, a.master), "Goblin"); g.GetInitiative() != 3 || g.InitiativeNext != nil {
		t.Errorf("the Goblin = %v, want 3 and nothing waiting", g)
	}
}

// lateBehindTheTurn is the running fight without Brisa with Pensantus (5) on turn, Brisa added and rolled to 8.
func lateBehindTheTurn(t *testing.T) *armed {
	t.Helper()
	a := newArmed(t)
	e := a.lateParty(t)
	a.pass(t)
	a.mustJoinLate(t, e, a.bri)
	a.lateRoll(t, a.bia, "Brisa", 5)
	return a
}

func TestCorrectInitiativeOfALatecomerBehindTheTurn(t *testing.T) {
	t.Parallel()
	a := lateBehindTheTurn(t)
	got := a.previewFix(t, "Brisa", 15)
	if got.GetActed() || !got.GetFirstNextRound() {
		t.Errorf("Brisa: %v, want acted false and first_next_round", got)
	}
}

func TestCorrectInitiativeOfANewMonsterInARunningFight(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		face  int32
		first bool // its first turn is in the next round
	}{
		{"it stands before the turn", 20, true},
		{"it stands after the turn", 3, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := lateBehindTheTurn(t)
			id := a.addGoblin(t, tc.face)
			res, err := a.correction(t, a.master, id, func(r *playv1.CorrectInitiativeRequest) { r.Total, r.DryRun = new(int32(2)), true })
			if err != nil {
				t.Fatalf("CorrectInitiative() error = %v", err)
			}
			if got := res.GetCorrection(); got.GetActed() || got.GetFirstNextRound() != tc.first {
				t.Errorf("the new Goblin: %v, want acted false and first_next_round %v", got, tc.first)
			}
		})
	}
}

// addGoblin puts one more goblin into the running fight, rolling face, and returns its id.
func (a *armed) addGoblin(t *testing.T, face int32) string {
	t.Helper()
	known := a.get(t, a.master).GetCombatants()
	a.h.roller.queue(int(face))
	if _, err := a.master.combat.AddCombatants(t.Context(), connect.NewRequest(&playv1.AddCombatantsRequest{
		CampaignId: a.campaignID, EncounterId: a.get(t, a.master).GetId(), IdempotencyKey: newKey(),
		Participants: []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
	})); err != nil {
		t.Fatalf("AddCombatants(a goblin) error = %v", err)
	}
	for _, c := range a.get(t, a.master).GetCombatants() {
		if !slices.ContainsFunc(known, func(k *playv1.Combatant) bool { return k.GetId() == c.GetId() }) {
			return c.GetId()
		}
	}
	t.Fatal("no goblin came in")
	return ""
}

// wantNotice checks what u reads of a combatant after a correction.
func (a *armed) wantNotice(t *testing.T, when string, u *user, label string, notice bool, first playv1.FirstTurn) {
	t.Helper()
	c := byLabel(t, a.get(t, u), label)
	if c.InitiativeFace != nil || c.InitiativeTreatedAs != nil {
		t.Errorf("%s: %s reads the d20 %v", when, label, c)
	}
	if c.GetInitiativeCorrected() != notice || c.GetFirstTurn() != first {
		t.Errorf("%s: %s: corrected %v, first turn %v, want %v, %v", when, label, c.GetInitiativeCorrected(), c.GetFirstTurn(), notice, first)
	}
}

func TestCorrectInitiativeHidesTheD20AndKeepsTheNoticeUntilTheNextTurn(t *testing.T) {
	t.Parallel()
	a := totals(t)
	a.turnTo(t, 2, "Toren")
	a.fix(t, "Pensantus", 13)
	if total, face := a.storedInitiative(t, a.id(t, "Pensantus")); total != 13 || face != 10 {
		t.Errorf("stored %d (d20 %d), want 13 and the d20 10 kept", total, face)
	}
	for _, u := range []*user{a.master, a.ana} {
		a.wantNotice(t, "before the turn", u, "Pensantus", true, playv1.FirstTurn_FIRST_TURN_THIS_ROUND)
	}
	a.turnTo(t, 2, "Pensantus")
	for _, u := range []*user{a.master, a.ana} {
		a.wantNotice(t, "its turn", u, "Pensantus", false, playv1.FirstTurn_FIRST_TURN_UNSPECIFIED)
	}
	a.turnTo(t, 4, "Toren")
	a.wantNotice(t, "rounds later", a.ana, "Pensantus", false, playv1.FirstTurn_FIRST_TURN_UNSPECIFIED)
}

func TestCorrectInitiativeIsUndone(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		first int32 // a waiting total to put before the watched call, 0 for none
		do    func(t *testing.T, a *armed)
	}{
		{"a correction at once", 0, func(t *testing.T, a *armed) {
			t.Helper()
			a.fix(t, "Goblin", 10)
		}},
		{"a correction that waits", 0, func(t *testing.T, a *armed) {
			t.Helper()
			a.fix(t, "Goblin", 19)
		}},
		{"one taken back", 19, func(t *testing.T, a *armed) {
			t.Helper()
			if _, err := a.takeBack(t, "Goblin"); err != nil {
				t.Fatalf("CorrectInitiative(take back) error = %v", err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := totals(t)
			a.turnTo(t, 2, "Pensantus")
			if tc.first != 0 {
				a.fix(t, "Goblin", tc.first)
			}
			newUndoWatch(t, a).run(t, tc.name, nil, func() { tc.do(t, a) })
		})
	}
}

// correctionLines are the lines of corrections that u reads.
func (a *armed) correctionLines(t *testing.T, u *user) []*playv1.CombatLogEntry {
	t.Helper()
	var out []*playv1.CombatLogEntry
	for _, r := range a.log(t, u, a.get(t, a.master)).GetRounds() {
		for _, e := range r.GetEntries() {
			if e.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_INITIATIVE_CORRECTED {
				out = append(out, e)
			}
		}
	}
	return out
}

func TestCorrectInitiativeLinesOfTheLog(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, label string
		hidden      bool
		everybody   bool
	}{
		{"a character", "Pensantus", false, true},
		{"a goblin the players see", "Goblin", false, false},
		{"a hidden goblin", "Goblin", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := totals(t)
			if tc.hidden {
				a.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, a.id(t, tc.label))
			}
			id := a.id(t, tc.label)
			from := byLabel(t, a.get(t, a.master), tc.label).GetInitiative()
			a.fix(t, tc.label, 13)
			lines := a.correctionLines(t, a.master)
			if len(lines) != 1 || lines[0].GetActorId() != id || lines[0].GetInitiative().GetFrom() != from || lines[0].GetInitiative().GetTo() != 13 {
				t.Fatalf("the master reads %v, want one line from %d to 13", lines, from)
			}
			want := 0
			if tc.everybody {
				want = 1
			}
			if got := a.correctionLines(t, a.caio); len(got) != want {
				t.Errorf("Caio reads %d lines, want %d", len(got), want)
			}
		})
	}
}

func TestCorrectInitiativeLineOfAPlayersCreatureIsEverybodys(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	e := a.toSalvia(t, a.summonersFight(t))
	res, err := a.summonWolves(t, a.bia, e, 8)
	if err != nil {
		t.Fatalf("CastSpell(conjure animals) error = %v", err)
	}
	answer, err := a.correction(t, a.master, res.GetSummonedCombatantIds()[0], func(r *playv1.CorrectInitiativeRequest) { r.Total, r.DryRun = new(int32(40)), true })
	if err != nil {
		t.Fatalf("CorrectInitiative(dry run) error = %v", err)
	}
	if _, err := a.correction(t, a.master, res.GetSummonedCombatantIds()[0], func(r *playv1.CorrectInitiativeRequest) {
		r.Total, r.Expected = new(int32(40)), answer.GetCorrection()
	}); err != nil {
		t.Fatalf("CorrectInitiative() error = %v", err)
	}
	lines := a.correctionLines(t, a.caio)
	if len(lines) != 1 || lines[0].GetInitiative().GetTogether() != 2 {
		t.Errorf("Caio reads %v, want one line of two creatures", lines)
	}
}

// both runs the two calls at the same moment.
func both(one, two func() error) (first, second error) {
	start := dbtest.NewBarrier(2)
	var wg sync.WaitGroup
	wg.Go(func() {
		start.Wait()
		first = one()
	})
	wg.Go(func() {
		start.Wait()
		second = two()
	})
	wg.Wait()
	return first, second
}

// wantDoneOrAborted fails on any error but aborted.
func wantDoneOrAborted(t *testing.T, call string, err error) {
	t.Helper()
	if err != nil && connect.CodeOf(err) != connect.CodeAborted {
		t.Errorf("%s: %v, want ok or aborted", call, err)
	}
}

// send is a write that reads nothing of the test, for a goroutine.
func (a *armed) send(t *testing.T, req *playv1.CorrectInitiativeRequest) func() error {
	t.Helper()
	return func() error {
		_, err := a.master.combat.CorrectInitiative(t.Context(), connect.NewRequest(req))
		return err
	}
}

func TestCorrectInitiativeBesideAnEndTurn(t *testing.T) {
	t.Parallel()
	a := totals(t)
	a.turnTo(t, 2, "Pensantus")
	e := a.get(t, a.master)
	goblin, on := a.id(t, "Goblin"), e.GetCurrentCombatantId()
	req := &playv1.CorrectInitiativeRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: goblin, IdempotencyKey: newKey(),
		Total: new(int32(19)), Expected: a.previewFix(t, "Goblin", 19),
	}
	corrected, passed := both(a.send(t, req), func() error {
		_, err := a.master.combat.EndTurn(t.Context(), connect.NewRequest(&playv1.EndTurnRequest{
			CampaignId: a.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey(), ExpectedCombatantId: on,
		}))
		return err
	})
	wantDoneOrAborted(t, "CorrectInitiative", corrected)
	if passed != nil {
		t.Errorf("EndTurn: %v", passed)
	}
	now := byLabel(t, a.get(t, a.master), "Goblin")
	want := int32(0)
	if corrected == nil {
		want = 19
	}
	if now.GetInitiative() != 9 || now.GetInitiativeNext() != want {
		t.Errorf("the Goblin = %v, want 9 with %d waiting (the write said %v)", now, want, corrected)
	}
	a.wantOnTurn(t, "after both", 2, "Goblin")
}

func TestTwoCorrectionsOfOneCombatantAtOnce(t *testing.T) {
	t.Parallel()
	a := totals(t)
	a.turnTo(t, 2, "Pensantus")
	request := func(total int32) *playv1.CorrectInitiativeRequest {
		return &playv1.CorrectInitiativeRequest{
			CampaignId: a.campaignID, EncounterId: a.get(t, a.master).GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(),
			Total: &total, Expected: a.previewFix(t, "Goblin", total),
		}
	}
	first, second := both(a.send(t, request(19)), a.send(t, request(18)))
	wantDoneOrAborted(t, "the correction of 19", first)
	wantDoneOrAborted(t, "the correction of 18", second)
	if first != nil && second != nil {
		t.Fatal("both corrections were refused")
	}
	got := byLabel(t, a.get(t, a.master), "Goblin").GetInitiativeNext()
	if (got != 19 || first != nil) && (got != 18 || second != nil) {
		t.Errorf("initiative_next = %d (19: %v, 18: %v)", got, first, second)
	}
}

// nextRoundOf are the labels of next_round_ids as u reads them.
func (a *armed) nextRoundOf(t *testing.T, u *user) string {
	t.Helper()
	e := a.get(t, u)
	var out []string
	for _, id := range e.GetNextRoundIds() {
		i := slices.IndexFunc(e.GetCombatants(), func(c *playv1.Combatant) bool { return c.GetId() == id })
		if i < 0 {
			t.Fatalf("next_round_ids names %s, which is not in the copy", id)
		}
		out = append(out, e.GetCombatants()[i].GetLabel())
	}
	return orderOf(out)
}

// wantNextRound fails unless the master and Toren's player read this next round and Pensantus' player reads none.
func (a *armed) wantNextRound(t *testing.T, when, master, toren string) {
	t.Helper()
	for who, c := range map[string]struct {
		u    *user
		want string
	}{"the master": {a.master, master}, "Toren's player": {a.caio, toren}, "another player": {a.ana, ""}} {
		if got := a.nextRoundOf(t, c.u); got != c.want {
			t.Errorf("%s: %s reads the next round %q, want %q", when, who, got, c.want)
		}
	}
}

func TestCorrectInitiativeSendsTheOrderOfTheNextRound(t *testing.T) {
	t.Parallel()
	a := totals(t)
	a.turnTo(t, 2, "Pensantus")
	a.wantNextRound(t, "nothing waits", "", "")
	a.fix(t, "Toren", 3) // it acted: it waits
	const next = "Brisa,Pensantus,Goblin,Capitão Goblin,Toren"
	a.wantNextRound(t, "waiting", next, next)
	if _, err := a.takeBack(t, "Toren"); err != nil {
		t.Fatalf("CorrectInitiative(take back) error = %v", err)
	}
	a.wantNextRound(t, "taken back", "", "")
	a.fix(t, "Toren", 3)
	a.turnTo(t, 3, "Brisa")
	a.wantNextRound(t, "the round changed", "", "")
}

func TestCorrectInitiativeSendsTheNextRoundOfASummonOfThree(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	e := a.toSalvia(t, a.summonersFight(t))
	res, err := a.cast(t, a.bia, e, "Sálvia", conjureAnimals, slotOfLevel(3), nil, func(r *playv1.CastSpellRequest) {
		r.Roll = &playv1.CastSpellRequest_D20Face{D20Face: 8}
		r.Summon = &playv1.SummonChoice{Option: 2, CreatureKeys: []string{"monster:ape", "monster:ape", "monster:ape", "monster:ape"}}
	})
	if err != nil {
		t.Fatalf("CastSpell(conjure animals) error = %v", err)
	}
	ids := res.GetSummonedCombatantIds()
	if _, err := a.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: ids[3], IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveCombatant() error = %v", err)
	}
	three := ids[:3]
	// The summon goes to the other end of the order from the side of the turn it is on, so the total waits.
	order := a.get(t, a.master)
	at := func(id string) int {
		return slices.IndexFunc(order.GetCombatants(), func(c *playv1.Combatant) bool { return c.GetId() == id })
	}
	total, first := int32(1), false
	if at(three[0]) > at(order.GetCurrentCombatantId()) {
		total, first = 99, true
	}
	answer, err := a.correction(t, a.master, three[0], func(r *playv1.CorrectInitiativeRequest) { r.Total, r.DryRun = &total, true })
	if err != nil {
		t.Fatalf("CorrectInitiative(dry run) error = %v", err)
	}
	if _, err := a.correction(t, a.master, three[0], func(r *playv1.CorrectInitiativeRequest) {
		r.Total, r.Expected = &total, answer.GetCorrection()
	}); err != nil {
		t.Fatalf("CorrectInitiative() error = %v", err)
	}
	for who, u := range map[string]*user{"the master": a.master, "their owner": a.bia} {
		next := a.get(t, u).GetNextRoundIds()
		end := 0
		if !first {
			end = len(next) - len(three)
		}
		if len(next) != len(a.get(t, u).GetCombatants()) || end < 0 {
			t.Fatalf("%s reads next_round_ids %v, want the whole copy", who, next)
		}
		if got := slices.Sorted(slices.Values(next[end : end+len(three)])); !slices.Equal(got, slices.Sorted(slices.Values(three))) {
			t.Errorf("%s reads next_round_ids %v, want the three creatures %v together at the end it moves to", who, next, three)
		}
	}
}

// A ridden mount takes its rider's place, so the correction that waits for the ride's end changes no next round.
func TestCorrectInitiativeWaitingOnARiddenMountSendsNoNextRound(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.fight(t)
	c.steed(t)
	c.fix(t, "Ogro", 30) // before Toren, who is on turn: it waits
	if got := c.nextRoundOf(t, c.master); !strings.HasPrefix(got, "Ogro,") {
		t.Errorf("before the mount the master reads the next round %q, want the Ogro first", got)
	}
	c.mustMount(t, c.caio, "Toren", "Ogro")
	if got := c.nextRoundOf(t, c.master); got != "" {
		t.Errorf("the master reads the next round %q, want none", got)
	}
}
