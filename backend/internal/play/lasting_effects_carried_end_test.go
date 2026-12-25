package play

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The end of a spell an NPC cast on Toren before the fight reads the same to the players and the table screen whether
// the hidden NPC came into the fight or not (RN-10). These tests need the database.

var (
	// The table screen's map revision is a hash that takes in the party's ids, so it differs between two parties.
	screenRevisionText = regexp.MustCompile(`"revision":-?\d+,?`)
	timeText           = regexp.MustCompile(`"\d{4}-\d\d-\d\dT[^"]*"`)
	// The hidden NPC's entry and turns take event numbers, so the lines after them have higher ones.
	lastSeqText   = regexp.MustCompile(`"lastSeq":"\d+",?`)
	endReasonText = regexp.MustCompile(`,?"reason[a-zA-Z]*":"[^"]*"`)
)

// carriedEnd is one way the spell ends: entered is what ends it in the party the NPC came into, and alone in the other.
type carriedEnd struct {
	class, subclass, spell string
	entered, alone         func(t *testing.T, a *armed, e *playv1.Encounter, spell string)
	forAll                 bool           // the spell is one every player reads
	drop                   *regexp.Regexp // what differs between the two ends by design
}

func TestTheEndOfACarriedSpellReadsTheSameWhetherItsHiddenCasterCameInOrNot(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]carriedEnd{
		"Bless ends by the clock": {
			class: "class:cleric", subclass: "subclass:life", spell: blessKey, entered: endByClock, alone: endByClock,
		},
		"Longstrider ends by the clock": {class: "class:druid", spell: longstriderKey, entered: endByClock, alone: endByClock},
		"Bless ends by the concentration or by the master": {
			class: "class:cleric", subclass: "subclass:life", spell: blessKey, entered: endByTheNPCsConcentration, alone: endByTheMaster, forAll: true, drop: endReasonText,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			with, without := c.readings(t, true), c.readings(t, false)
			for reader, want := range without {
				if with[reader] != want {
					t.Errorf("%s reads\n%s\nwant\n%s", reader, with[reader], want)
				}
				if strings.Contains(with[reader]+want, "Acolyte") {
					t.Errorf("%s reads the name of the hidden caster", reader)
				}
			}
		})
	}
}

// readings are all the players and the table screen read after the spell ends, with each log since before the end.
func (c carriedEnd) readings(t *testing.T, comesIn bool) map[string]string {
	t.Helper()
	a, npc := npcCaster(t, c.class, c.subclass, c.spell)
	e := a.lateParty(t)
	a.master.markCurrentMap(t, a.campaignID, a.mapID)
	a.showCombat(t)
	end := c.alone
	if comesIn {
		e, end = a.mustJoinLate(t, e, npc), c.entered
	}
	if c.forAll {
		a.execSQL(t, `UPDATE combatant_states SET audience = 'all' WHERE source_key = $1`, c.spell)
	}
	users := map[string]*user{"the target's player": a.caio, "another player": a.ana, "a third player": a.bia}
	since := map[string]int64{}
	for name, u := range users {
		since[name] = a.log(t, u, e).GetLastSeq()
	}
	end(t, a, e, c.spell)
	if n := a.combatRows(t, c.spell); n != 0 {
		t.Fatalf("%d effects of %s after the end, want none", n, c.spell)
	}
	read := a.playerReadings(t, e)
	for name, u := range users {
		read[name+"'s log since"] = a.logSince(t, u, e, since[name])
	}
	return a.sameParty(t, e, read, c.drop)
}

// sameParty writes the readings without what differs between two parties: ids, times and the table screen's revision.
func (a *armed) sameParty(t *testing.T, e *playv1.Encounter, read map[string]proto.Message, drop *regexp.Regexp) map[string]string {
	t.Helper()
	names := a.partyNames(t, e)
	out := map[string]string{}
	for reader, msg := range read {
		if log, ok := msg.(*playv1.ListCombatLogResponse); ok {
			oneLineOfEach(log)
		}
		var compact bytes.Buffer // protojson adds random spaces on purpose
		if err := json.Compact(&compact, []byte(asJSON(t, msg))); err != nil {
			t.Fatalf("compact what %s reads: %v", reader, err)
		}
		text := timeText.ReplaceAllString(plain(compact.String(), names), `"<time>"`)
		text = lastSeqText.ReplaceAllString(text, "")
		if reader == "the table screen" {
			text = screenRevisionText.ReplaceAllString(text, "")
		}
		if drop != nil {
			text = drop.ReplaceAllString(text, "")
		}
		out[reader] = text
	}
	return out
}

// oneLineOfEach leaves one of the two equal lines the master's end of an effect writes.
func oneLineOfEach(log *playv1.ListCombatLogResponse) {
	for _, r := range log.GetRounds() {
		r.Entries = slices.CompactFunc(r.Entries, func(x, y *playv1.CombatLogEntry) bool {
			return x.GetEffect() != nil && x.GetTargetId() == y.GetTargetId() && proto.Equal(x.GetEffect(), y.GetEffect())
		})
	}
}

// endByClock puts the spell's last round at the current one and passes turns until it is gone.
func endByClock(t *testing.T, a *armed, e *playv1.Encounter, spell string) {
	t.Helper()
	a.execSQL(t, `UPDATE combatant_states SET ends_round = (SELECT round FROM encounters WHERE id = $1) WHERE encounter_id = $1 AND source_key = $2`, e.GetId(), spell)
	for range 8 {
		if a.combatRows(t, spell) == 0 {
			return
		}
		a.pass(t)
	}
}

func endByTheNPCsConcentration(t *testing.T, a *armed, e *playv1.Encounter, _ string) {
	t.Helper()
	a.endConcentration(t, e, "Acolyte")
}

func endByTheMaster(t *testing.T, a *armed, e *playv1.Encounter, spell string) {
	t.Helper()
	held := a.effectsOf(t, e, "Toren", spell)
	if len(held) != 1 {
		t.Fatalf("Toren's effects of %s = %v, want one", spell, held)
	}
	if _, err := a.master.lasting.EndLastingEffect(t.Context(), connect.NewRequest(&playv1.EndLastingEffectRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey(), EffectId: held[0].GetId(), Scope: playv1.EffectEndScope_EFFECT_END_SCOPE_THIS,
	})); err != nil {
		t.Fatalf("EndLastingEffect() error = %v", err)
	}
}
