package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	campaignsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaigns/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The undo of the master's answer to a kept save (MEURPG_TEST_DATABASE_URL).

// fireballWithItsRoll casts Fireball on the hidden Draco and on a Goblin, rolls the Goblin's damage, which is the area's
// one roll, and returns the window of Draco's failed save.
func fireballWithItsRoll(t *testing.T, a *armed) *playv1.ReactionWindow {
	t.Helper()
	a.h.roller.queue(1, 1)
	if _, err := a.cast(t, a.ana, a.get(t, a.master), "Pensantus", fireball, slotOfLevel(3), nil, func(r *playv1.CastSpellRequest) {
		r.Area = &playv1.CastSpellRequest_Origin{Origin: at(10, 5)}
	}); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	pending := a.mustOptions(t, a.master, a.get(t, a.master), "Pensantus").GetPendingDamages()
	if len(pending) != 1 {
		t.Fatalf("pending damages = %v, want the Goblin's", pending)
	}
	a.h.roller.queue(3, 3, 3, 3, 3, 3, 3, 3)
	a.mustDamage(t, a.master, a.get(t, a.master), pending[0].GetId(), inAppDamage)
	return a.windowOf(t, a.master, resistKind)
}

// withoutWindowRows leaves out of a difference the rows of the reaction windows: the undo of a cast closes its window and
// keeps the row.
func withoutWindowRows(diff []string) []string {
	return slices.DeleteFunc(diff, func(l string) bool { return strings.Contains(l, "db/reaction_windows[") })
}

// The undo of the answer puts everything back as before it, and the cast undone after that leaves the combat as before
// the cast.
func TestUndoOfTheAnswerToAKeptSave(t *testing.T) {
	t.Parallel()
	cloud := func(t *testing.T, a *armed) *playv1.ReactionWindow {
		t.Helper()
		return cloudAt(t, a, 10, 5, 1, 1)
	}
	hands := func(t *testing.T, a *armed) *playv1.ReactionWindow {
		t.Helper()
		return quietWindow(t, a, 1)
	}
	for _, tc := range []keptSaveUndo{
		{"let pass with the roll of the area made", campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_KEEP_HIDDEN, fireballWithItsRoll, true, nil},
		{"used with the roll of the area made", campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_KEEP_HIDDEN, fireballWithItsRoll, true, []string{"Draco"}},
		{"used", campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_KEEP_HIDDEN, hands, false, []string{"Draco"}},
		{"an effect held by concentration", campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_KEEP_HIDDEN, cloud, false, nil},
		{"a creature that appears", campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_REVEAL, hands, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.run(t)
		})
	}
}

// keptSaveUndo is one answer to a kept save that is undone, and then its cast.
type keptSaveUndo struct {
	name   string
	rule   campaignsv1.HiddenAreaHitRule
	cast   func(*testing.T, *armed) *playv1.ReactionWindow
	rolled bool // the cast left a damage roll of its own, which is undone before it
	resist []string
}

func (tc keptSaveUndo) run(t *testing.T) {
	t.Helper()
	a, _ := quietFight(t, []string{"Draco"}, "Draco")
	a.put(t, "Goblin", 11, 5)
	a.setRules(t, func(r *campaignsv1.TableRules) { r.HiddenAreaHits = tc.rule })
	watch := newUndoWatch(t, a)
	beforeCast := watch.picture(t)
	w := tc.cast(t, a)

	watch.run(t, "the answer", nil, func() { a.mustResist(t, w, tc.resist...) })

	if got := a.resistSpentBy(t, "Draco"); got != 0 {
		t.Errorf("uses spent after the undo = %d, want 0", got)
	}
	if a.windowOf(t, a.master, resistKind) == nil {
		t.Fatal("the window did not open again")
	}
	if tc.rolled {
		a.undoLast(t, a.get(t, a.master))
	}
	a.undoLast(t, a.get(t, a.master)) // the cast, with the window open again
	if diff := withoutWindowRows(difference(beforeCast, watch.picture(t))); len(diff) != 0 {
		t.Errorf("after the undo of the cast the combat differs by\n%s", strings.Join(diff, "\n"))
	}
	if n := a.count(t, `SELECT count(*) FROM reaction_windows WHERE status = 'open'`); n != 0 {
		t.Errorf("open windows = %d, want 0", n)
	}
}

// The cast undone with its window never answered.
func TestUndoOfACastWithAKeptSave(t *testing.T) {
	t.Parallel()
	a, _ := quietFight(t, []string{"Draco"}, "Draco")
	watch := newUndoWatch(t, a)
	before := watch.picture(t)
	quietWindow(t, a, 1)
	a.undoLast(t, a.get(t, a.master))
	if diff := withoutWindowRows(difference(before, watch.picture(t))); len(diff) != 0 {
		t.Errorf("after the undo of the cast the combat differs by\n%s", strings.Join(diff, "\n"))
	}
}

// The window that opens again is answered the other way, and the caster's player reads the same before the answer, after
// it and after its undo. The same undo sent twice is made once.
func TestUndoOfTheAnswerThenTheOtherAnswer(t *testing.T) {
	t.Parallel()
	a, e := quietFight(t, []string{"Draco"}, "Draco")
	a.setRules(t, func(r *campaignsv1.TableRules) {
		r.HiddenAreaHits = campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_KEEP_HIDDEN
	})
	w := quietWindow(t, a, 1)
	read := func() []proto.Message {
		t.Helper()
		combat := a.get(t, a.ana)
		combat.Revision = 0 // every action of the combat moves it on
		return []proto.Message{a.log(t, a.ana, e), combat, a.mustOptions(t, a.ana, a.get(t, a.ana), "Pensantus")}
	}
	same := func(when string, want []proto.Message) {
		t.Helper()
		for i, got := range read() {
			if !proto.Equal(want[i], got) {
				t.Errorf("%s the player's read %d changed:\n%v\n%v", when, i, want[i], got)
			}
		}
	}
	before := read()
	a.mustResist(t, w, "Draco")
	same("after the answer", before)

	req := &playv1.UndoLastActionRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey(),
		ExpectedEventId: a.log(t, a.master, e).GetUndoableEventId(),
	}
	for range 2 {
		if _, err := a.master.combat.UndoLastAction(t.Context(), connect.NewRequest(req)); err != nil {
			t.Fatalf("UndoLastAction() error = %v", err)
		}
	}
	same("after the undo", before)
	if _, found := a.damageTo(t, "Draco"); found {
		t.Error("Draco's damage waits after the undo")
	}

	again := a.windowOf(t, a.master, resistKind)
	if offers := again.GetLegendaryResistance().GetOffers(); len(offers) != 1 || offers[0].GetUsesLeft() != 3 {
		t.Fatalf("the offers = %v, want Draco's with 3 uses", offers)
	}
	a.mustResist(t, again)
	if half, found := a.damageTo(t, "Draco"); !found || half {
		t.Errorf("after the pass: damage found %v half %v, want the whole damage", found, half)
	}
}
