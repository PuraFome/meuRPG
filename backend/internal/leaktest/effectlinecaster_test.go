package leaktest

import (
	"regexp"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The line of an effect added, changed or ended (RN-10): a player who does not see its caster reads it as the line of an
// effect with no source, naming nobody; one who sees the caster reads the name.

// castFrom casts the key on the targets from the caster ("" for an effect with no source) and returns the effect's id.
func (z *effTable) castFrom(key, caster string, targets []string, rounds int32) string {
	z.t.Helper()
	z.clear()
	var ids []string
	for _, s := range targets {
		ids = append(ids, z.ids[s])
	}
	must(z.master.lasting.AddLastingEffect(z.t.Context(), rq(&playv1.AddLastingEffectRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), IdempotencyKey: newKey(), CatalogKey: key, TargetIds: ids, CasterId: z.ids[caster],
		Duration: &playv1.EffectDurationChoice{Kind: playv1.EffectDurationKind_EFFECT_DURATION_KIND_ROUNDS, Rounds: rounds, AnchorCombatantId: z.ids["ana"]},
		Audience: playv1.EffectAudience_EFFECT_AUDIENCE_ALL,
	})))
	held := must(z.master.lasting.ListLastingEffects(z.t.Context(), rq(&playv1.ListLastingEffectsRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()}))).GetEffects()
	if len(held) == 0 {
		z.t.Fatalf("cast from %q on %v made no effect", caster, targets)
	}
	return held[0].GetId()
}

// screen is the table screen's stage.
func (z *effTable) screen() *playv1.GetTableScreenResponse {
	z.t.Helper()
	return must(z.master.screen.GetTableScreen(z.t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: z.campaign})))
}

// sameWorld sets aside what differs between two tables by nature: the combatants' ids, read by their symbols, the other
// ids and the times.
func (z *effTable) sameWorld(text string) string {
	for sym, id := range z.ids {
		text = strings.ReplaceAll(text, id, "<"+sym+">")
	}
	return normalizeRead(text)
}

// casterStep is the last step of a row, on the effect cast before it (rounds 0: none is cast before).
type casterStep struct {
	name   string
	rounds int32
	act    func(z *effTable, caster, id string)
}

var casterSteps = []casterStep{
	{"added", 0, func(z *effTable, caster, _ string) { z.castFrom("spell:longstrider", caster, []string{"ana"}, 10) }},
	{"duration changed", 10, func(z *effTable, _, id string) {
		must(z.master.lasting.ChangeLastingEffectDuration(z.t.Context(), rq(&playv1.ChangeLastingEffectDurationRequest{
			CampaignId: z.campaign, EncounterId: z.enc.GetId(), IdempotencyKey: newKey(), EffectId: id,
			Duration: &playv1.EffectDurationChoice{Kind: playv1.EffectDurationKind_EFFECT_DURATION_KIND_ROUNDS, Rounds: 5, AnchorCombatantId: z.ids["ana"]},
		})))
	}},
	{"ended when its time runs out", 1, func(z *effTable, _, _ string) { z.untilEnded() }},
	{"ended by the master", 10, func(z *effTable, _, id string) { z.endEffect(id) }},
}

func (z *effTable) endEffect(id string) {
	z.t.Helper()
	must(z.master.lasting.EndLastingEffect(z.t.Context(), rq(&playv1.EndLastingEffectRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), IdempotencyKey: newKey(), EffectId: id, Scope: playv1.EffectEndScope_EFFECT_END_SCOPE_THIS,
	})))
}

func (z *effTable) hide(sym string, hidden bool) {
	z.t.Helper()
	must(z.master.combat.SetCombatantHidden(z.t.Context(), rq(&playv1.SetCombatantHiddenRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.ids[sym], IdempotencyKey: newKey(), Hidden: hidden,
	})))
}

func (z *effTable) remove(sym string) {
	z.t.Helper()
	must(z.master.combat.RemoveCombatant(z.t.Context(), rq(&playv1.RemoveCombatantRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.ids[sym], IdempotencyKey: newKey(),
	})))
}

// casterCase is one comparison: the same is done on two tables, one with the effect cast by the caster and one with no
// source. only is what the master does on the first alone, before or after the last step's mark.
type casterCase struct {
	name     string
	opts     effOptions
	caster   string
	rounds   int32
	before   func(z *effTable, caster string)     // on both, before anything is cast
	mid      func(z *effTable)                    // on both, after the casting and before the mark
	last     func(z *effTable, caster, id string) // the step the since_seq read follows
	drop     *regexp.Regexp                       // what differs between the two tables by design
	noCard   bool                                 // the step takes the effect itself away on the caster's table, so Ana's card differs
	newSince bool                                 // the step changes what the caster's table reads, so the since_seq read before it differs
}

// The card's origin of an effect added by hand says whether a caster stands behind it: it is no part of the line.
var (
	cardOrigin  = regexp.MustCompile(`"originPt":\s*"[^"]*",?`)
	effCounters = regexp.MustCompile(`"(revision|lastSeq)":\s*"?\d+"?,?`)
	// The table screen's map revision is a hash that takes in the table's ids, so it differs between two tables.
	screenRevision = regexp.MustCompile(`"revision":\s*"?-?\d+"?,?`)
	// A player's revision counts every event that is not secret, whoever it is about.
	revisionOnly = regexp.MustCompile(`"revision":\s*"?\d+"?,?`)
	endReason    = regexp.MustCompile(`"reason[a-zA-Z]*":\s*"[^"]*",?`)
)

// readings are all the answers of the target's player, another player and the table screen: the whole log, the log since
// the number read before the last step, the combat and the screen.
func (r casterCase) readings(t *testing.T, caster string) map[string]string {
	t.Helper()
	z := newEffTableWith(t, r.opts)
	if r.before != nil {
		r.before(z, r.caster)
	}
	var id string
	if r.rounds > 0 {
		id = z.castFrom("spell:longstrider", caster, []string{"ana"}, r.rounds)
	}
	if r.mid != nil {
		r.mid(z)
	}
	readers := map[string]*person{"ana": z.ana, "caio": z.caio}
	since := map[string]int64{}
	for name, p := range readers {
		since[name] = z.log(p).GetLastSeq()
	}
	r.last(z, caster, id)
	out := map[string]string{"the table screen": jsonOf(z.screen())}
	for name, p := range readers {
		out[name+"'s log"] = jsonOf(z.log(p))
		if !r.newSince {
			out[name+"'s log since"] = jsonOf(must(p.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId(), SinceSeq: since[name]}))))
		}
		if !r.noCard || name != "ana" {
			out[name+"'s combat"] = jsonOf(z.encounterOf(p))
		}
	}
	for name, text := range out {
		text = cardOrigin.ReplaceAllString(z.sameWorld(text), "")
		if name == "the table screen" {
			text = screenRevision.ReplaceAllString(text, "")
		}
		if r.drop != nil {
			text = r.drop.ReplaceAllString(text, "")
		}
		out[name] = text
	}
	return out
}

func (r casterCase) check(t *testing.T) {
	t.Helper()
	with, without := r.readings(t, r.caster), r.readings(t, "")
	for reader, want := range without {
		if with[reader] != want {
			t.Errorf("%s reads\n%s\nwant\n%s", reader, with[reader], want)
		}
	}
}

// casterRows are the rows of a caster no player of the row sees, for every last step.
func casterRows() []casterCase {
	fixed := effOptions{fixedOrder: true}
	hideC := func(z *effTable, _ string) { z.hide("C", true) }
	hideB := func(z *effTable, _ string) { z.hide("B", true) }
	var rows []casterCase
	for _, s := range casterSteps {
		for _, r := range []casterCase{
			{name: "in the fog", opts: fixed, caster: "C"},
			{name: "hidden in the fog", opts: fixed, caster: "C", before: hideC},
			{name: "hidden where a reader sees it", opts: fixed, caster: "B", before: hideB},
			{name: "hidden on a map with no fog", opts: effOptions{fixedOrder: true, noFog: true}, caster: "B", before: hideB},
		} {
			r.name, r.rounds, r.last = s.name+", "+r.name, s.rounds, s.act
			rows = append(rows, r)
		}
	}
	return rows
}

// The master hides, shows or removes a caster a player does not see: the players read as when nothing was done.
func casterMoves() []casterCase {
	var rows []casterCase
	for name, act := range map[string]func(z *effTable){
		"hidden":  func(z *effTable) { z.hide("C", true) },
		"shown":   func(z *effTable) { z.hide("C", true); z.hide("C", false) },
		"removed": func(z *effTable) { z.remove("C") },
	} {
		rows = append(rows, casterCase{
			name: "the caster " + name, opts: effOptions{fixedOrder: true}, caster: "C", rounds: 10, drop: revisionOnly, noCard: name == "removed",
			last: func(z *effTable, caster, _ string) {
				if caster != "" {
					act(z)
				}
			},
		})
	}
	return rows
}

func TestRN10_TheLineOfAnEffectOfAnUnseenCasterReadsAsOneWithNoSource(t *testing.T) {
	// A caster seen when the line was written and hidden since, and then taken away: both tables do the same to B. Its line
	// changed for who read its name, so the log's number moved for them. An effect added by hand goes with its caster's row.
	hideB := func(z *effTable) { z.hide("B", true) }
	rows := append(casterRows(), casterMoves()...)
	rows = append(rows,
		casterCase{name: "seen at the line, hidden since", opts: effOptions{fixedOrder: true}, caster: "B", rounds: 10, last: func(z *effTable, _, _ string) { z.hide("B", true) }, drop: effCounters, newSince: true},
		casterCase{name: "seen at the line, hidden and then removed", opts: effOptions{fixedOrder: true}, caster: "B", rounds: 10, mid: hideB, last: func(z *effTable, _, _ string) { z.remove("B") }, drop: effCounters, noCard: true},
	)
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) { r.check(t) })
	}
}

// An effect the caster's concentration holds ends with it, and reads as an effect with no source the master ends.
func TestRN10_TheEndOfAnUnseenCastersConcentrationNamesNobody(t *testing.T) {
	for name, hidden := range map[string]bool{"in the fog": false, "hidden": true} {
		t.Run(name, func(t *testing.T) {
			with, without := concentrationEnd(t, "C", hidden), concentrationEnd(t, "", hidden)
			for reader, want := range without {
				if with[reader] != want {
					t.Errorf("%s reads\n%s\nwant\n%s", reader, with[reader], want)
				}
			}
		})
	}
}

// concentrationEnd are the answers after a Bless of the caster on Ana ends with the caster's concentration, or, with no
// caster, when the master ends it. The reason of the end, which names how it ended, is set aside.
func concentrationEnd(t *testing.T, caster string, hidden bool) map[string]string {
	t.Helper()
	z := newEffTableWith(t, effOptions{fixedOrder: true})
	if hidden {
		z.hide("C", true)
	}
	id := z.castFrom("spell:bless", caster, []string{"ana"}, 10)
	z.mark()
	if caster == "" {
		z.endEffect(id)
	} else {
		must(z.master.combat.EndConcentration(t.Context(), rq(&playv1.EndConcentrationRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.ids[caster], IdempotencyKey: newKey()})))
	}
	out := map[string]string{"the table screen": screenRevision.ReplaceAllString(z.sameWorld(jsonOf(z.screen())), "")}
	for reader, p := range map[string]*person{"ana": z.ana, "caio": z.caio} {
		lines := z.entriesOf(p, effEnded)
		same := func(l *playv1.CombatLogEntry) bool { return proto.Equal(l, lines[0]) }
		if len(lines) == 0 || caster != "" && len(lines) != 1 || !same(lines[len(lines)-1]) { // the master's end writes its line twice
			t.Fatalf("%s reads %v, want one line", reader, lines)
		}
		out[reader+"'s line"] = endReason.ReplaceAllString(z.sameWorld(jsonOf(lines[0])), "")
		out[reader+"'s combat"] = endReason.ReplaceAllString(effCounters.ReplaceAllString(z.sameWorld(jsonOf(z.encounterOf(p))), ""), "")
	}
	return out
}

// A line with a caster the master has hidden is one the players read, so the master's copy of it is not marked hidden.
func TestRN10_TheMastersLineOfAHiddenCastersEffectIsNotMarkedHidden(t *testing.T) {
	z := newEffTable(t, false)
	z.mark()
	z.castFrom("spell:longstrider", "B", []string{"ana"}, 10)
	for _, name := range []string{"hidden", "removed"} {
		if name == "hidden" {
			z.hide("B", true)
		} else {
			z.remove("B")
		}
		got := z.entriesOf(z.master, effAdded)
		if len(got) != 1 || got[0].GetHidden() {
			t.Errorf("after B was %s, the master reads %v, want one line not marked hidden", name, got)
		}
	}
}

// A monster's cast that leaves an effect is the line of a cast, not of an effect: hiding or removing the monster takes it back.
func TestRN10_TheLineOfACastThatLeftAnEffectGoesWithItsHiddenCaster(t *testing.T) {
	z := newEffTable(t, false)
	ctx := t.Context()
	res := must(z.master.combat.AddMonsters(ctx, rq(&playv1.AddMonstersRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), IdempotencyKey: newKey(), CreatureKey: "monster:acolyte", Hidden: new(false),
	})))
	monk := res.GetCombatantIds()[0]
	z.ids["monk"] = monk
	z.put("monk", 4, 5)
	z.until(func() bool { return z.encounterOf(z.master).GetCurrentCombatantId() == monk })
	must(z.master.combat.CastSpell(ctx, rq(&playv1.CastSpellRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), CasterId: monk, SpellKey: "spell:bless", Slot: &playv1.SpellSlot{Level: 1},
		Targets: []*playv1.SpellTarget{{CombatantId: z.ids["ana"]}}, IdempotencyKey: newKey(),
	})))
	casts := func() int {
		n := 0
		for _, r := range z.log(z.ana).GetRounds() {
			for _, en := range r.GetEntries() {
				if en.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_SPELL_CAST {
					n++
				}
			}
		}
		return n
	}
	if got := casts(); got != 1 {
		t.Fatalf("Ana reads %d cast lines, want 1", got)
	}
	z.hide("monk", true)
	if got := casts(); got != 0 {
		t.Errorf("Ana reads %d cast lines of the hidden caster, want none", got)
	}
	z.remove("monk")
	if got := casts(); got != 0 {
		t.Errorf("Ana reads %d cast lines of the removed caster, want none", got)
	}
}

// Caio sees NPC B, so he reads its name on the line; Ana does not. Both lines stay as they were when B leaves the combat (#1909):
// his keeps the name, and hers goes on naming nobody.
func TestRN10_ASeenCasterIsNamedAndItsLineStaysWhenItLeaves(t *testing.T) {
	z := newEffTable(t, false)
	z.mark()
	z.castFrom("spell:longstrider", "B", []string{"ana"}, 10)
	want := map[string]string{"ana": "", "caio": z.label["B"], "master": z.label["B"]}
	named := func(when string) {
		for name, p := range z.readers() {
			got := z.entriesOf(p, effAdded)
			if len(got) != 1 || got[0].GetActorLabel() != want[name] || (got[0].GetActorId() == "") != (want[name] == "") {
				t.Errorf("%s, %s reads %v, want one line with the actor %q", when, name, got, want[name])
			}
		}
	}
	named("before B leaves")
	before := map[string]*playv1.CombatLogEntry{}
	for name, p := range z.readers() {
		before[name] = z.entriesOf(p, effAdded)[0]
	}
	z.remove("B")
	named("after B left")
	for name, p := range z.readers() {
		wantSameLines(t, name, plain(t, before[name]), plain(t, z.entriesOf(p, effAdded)[0]))
	}
}
