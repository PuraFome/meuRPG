package leaktest

import (
	"bytes"
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// The reminder of what a shadow's drain does after the hit (#1637) is the master's alone, open and closed: the two
// players and the table screen read no offer, none of its text and no line of the closing.
func TestTheReminderOfAHitIsTheMasters(t *testing.T) {
	w := newWorld(t)
	shadow := w.monsterOnTurn("monster:shadow", w.secrets.public("shadow-name"), false)
	offer := w.hitTorenFor(shadow, w.firstAttack(shadow), playv1.HitRiderKind_HIT_RIDER_KIND_REMINDER)
	offers, text := []byte(`"hitRiders"`), []byte("Strength score")
	if !bytes.Contains([]byte(offer.GetText()), text) {
		t.Fatalf("the master's reminder = %v: the rest proves nothing", offer)
	}
	w.noReminderFor(t, "open", offers, text)
	lines := len(w.logOfPerson(w.ana))
	players := []*person{w.ana, w.caio}
	streams, seen := map[*person]*streamWatcher{}, map[*person]int{}
	for _, p := range players {
		streams[p] = w.watchStream(p)
	}
	w.settle(streams[w.ana], streams[w.caio]) // what the hit still had to send is out
	for _, p := range players {
		seen[p] = streams[p].count()
	}
	ans := w.master.call(playv1connect.CombatServiceUseHitRiderProcedure, &playv1.UseHitRiderRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), RiderId: offer.GetId(), Choice: playv1.HitRiderChoice_HIT_RIDER_CHOICE_DECLINE, IdempotencyKey: newKey(),
	})
	if !ans.ok() {
		t.Fatalf("close the reminder: status %d %s", ans.status, ans.body)
	}
	w.noReminderFor(t, "closed", offers, text)
	if got := len(w.logOfPerson(w.ana)); got != lines {
		t.Errorf("Ana's log grew from %d to %d lines", lines, got)
	}
	w.settle(streams[w.ana], streams[w.caio]) // the marker comes after whatever the closing sent
	for _, p := range players {
		if heard := eventsAfter(streams[p], seen[p]); len(heard) != 0 {
			t.Errorf("%s's stream heard the closing: %v", p.name, heard)
		}
	}
}

// The reminder a failed save against a life drain leaves (#1644), with the number the maximum drops by, is the
// master's alone, as the card before it.
func TestTheNumberOfALifeDrainIsTheMasters(t *testing.T) {
	w := newWorld(t)
	specter := w.monsterOnTurn("monster:specter", w.secrets.public("specter-name"), false)
	card := w.hitTorenFor(specter, w.firstAttack(specter), playv1.HitRiderKind_HIT_RIDER_KIND_CREATURE)
	w.scriptD20(1)
	if ans := w.applyRider(card.GetId()); !ans.ok() {
		t.Fatalf("apply the drain: status %d %s", ans.status, ans.body)
	}
	offers, text := []byte(`"hitRiders"`), []byte("o dano sofrido")
	if master := jsonOf(must(w.master.combat.GetEncounter(t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: w.campaign})))); !strings.Contains(master, string(text)) {
		t.Fatalf("the master reads no number: the rest proves nothing: %s", shorten([]byte(master)))
	}
	w.noReminderFor(t, "after the failed save", offers, text)
}

// noReminderFor fails when a player's reads or the table screen hold the offer or its text.
func (w *world) noReminderFor(t *testing.T, when string, offers, text []byte) {
	t.Helper()
	holds := func(body []byte) bool { return bytes.Contains(body, offers) || bytes.Contains(body, text) }
	for _, p := range []*person{w.ana, w.caio} {
		for _, r := range w.readsOf(p) {
			if holds(r.body) {
				t.Errorf("%s, %s reads the reminder: %s", when, p.name, shorten(r.body))
			}
		}
	}
	screen := []byte(jsonOf(must(w.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign})))))
	if holds(screen) {
		t.Errorf("%s, the table screen carries the reminder: %s", when, shorten(screen))
	}
}
