package leaktest

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Compares the answer of a waiting save with a twin combat (RN-10).

// waitedSetting is where the creature is when the area is cast, and what changes before the save is answered.
type waitedSetting struct {
	name                string
	hidden, fog, litNow bool
}

// waitedRead is what one combat gave around the answer: the kinds of hint of each player, and the logs and the table screen
// before and after it. ended has whom each line of an ended effect names to each player after it: read leaves them out.
type waitedRead struct {
	hints        map[string][]string
	before, read map[string]string
	ended        map[string][]string
	dragon       string
}

// The number a log is read from counts the events of the whole combat, and the lines of the table screen are its log.
var (
	waitedSeq    = regexp.MustCompile(`"lastSeq":\s*"\d+",?`)
	waitedScreen = regexp.MustCompile(`"log":\s*\[[^\]]*\]`)
)

func (q *quietSaveTable) logsAndScreen(t *testing.T) (out map[string]string, ended map[string][]string) {
	t.Helper()
	w, ctx := q.w, t.Context()
	out, ended = map[string]string{"screen": q.reads(t)["screen"]}, map[string][]string{}
	for _, p := range []*person{w.ana, w.caio} {
		log := must(p.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: q.encounter})))
		for _, round := range log.GetRounds() {
			round.Entries = slices.DeleteFunc(round.Entries, func(e *playv1.CombatLogEntry) bool {
				if e.GetEffect().GetChange() != playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_ENDED {
					return false
				}
				ended[p.name] = append(ended[p.name], e.GetActorLabel())
				return true
			})
		}
		out[p.name] = normalizeRead(jsonOf(log))
	}
	return out, ended
}

type waitedCase struct {
	at      waitedSetting
	holding bool
	// reached says the area reaches the creature; keep and face are the master's answer then.
	reached, keep bool
}

// waitedScene is the combat of a case.
type waitedScene struct {
	*quietSaveTable
	t *testing.T
}

func (s waitedScene) exec(sql string, args ...any) {
	s.t.Helper()
	if _, err := s.w.pool.Exec(s.t.Context(), sql, args...); err != nil {
		s.t.Fatal(err)
	}
}

func (s waitedScene) light(level mapsv1.LightLevel) {
	s.t.Helper()
	must(s.w.master.maps.SetMapFog(s.t.Context(), rq(&mapsv1.SetMapFogRequest{CampaignId: s.w.campaign, MapId: s.w.fogMap, FogEnabled: new(true), BaseLight: level.Enum()})))
}

func (s waitedScene) move(id string, col, row int32) {
	s.t.Helper()
	must(s.w.master.combat.MoveCombatant(s.t.Context(), rq(&playv1.MoveCombatantRequest{CampaignId: s.w.campaign, EncounterId: s.encounter, CombatantId: id, IdempotencyKey: newKey(), Col: col, Row: row})))
}

func (s waitedScene) show() {
	s.t.Helper()
	must(s.w.master.combat.SetCombatantHidden(s.t.Context(), rq(&playv1.SetCombatantHiddenRequest{CampaignId: s.w.campaign, EncounterId: s.encounter, CombatantId: s.dragon, IdempotencyKey: newKey()})))
}

// place puts the creatures, the concentration and what it holds where the case has them.
func (s waitedScene) place(c waitedCase) {
	s.t.Helper()
	if c.at.fog {
		s.show()
		s.light(mapsv1.LightLevel_LIGHT_LEVEL_DARK)
	}
	for _, other := range s.read().GetCombatants() {
		if id := other.GetId(); id != s.dragon && id != s.caster && id != s.toren {
			s.move(id, 18, 5)
		}
	}
	s.move(s.dragon, 20, 4)
	s.exec(`UPDATE combatants SET concentration_spell = 'spell:web' WHERE id = $1`, s.dragon)
	if c.holding {
		s.exec(`INSERT INTO combatant_states (encounter_id, combatant_id, kind, started_round, created_at, group_id, source_key, source_kind, duration_kind, concentration, source_id, player_visible, audience)
			SELECT encounter_id, id, 'effect', 1, now(), gen_random_uuid(), 'spell:web', 'spell', 'concentration', true, $2, true, 'all' FROM combatants WHERE id = $1`, s.toren, s.dragon)
	}
}

// castArea casts Fireball, short of the creature when the case does not reach it, and rolls and applies the damage.
func (s waitedScene) castArea(c waitedCase) {
	s.t.Helper()
	w, ctx := s.w, s.t.Context()
	origin := int32(14)
	if c.reached {
		origin = 20
		w.scriptD20(s.d20)
	}
	w.scriptD20(s.d20)
	must(w.ana.combat.CastSpell(ctx, rq(&playv1.CastSpellRequest{
		CampaignId: w.campaign, EncounterId: s.encounter, CasterId: s.caster, SpellKey: "spell:fireball", Slot: &playv1.SpellSlot{Level: 3}, IdempotencyKey: newKey(),
		Area: &playv1.CastSpellRequest_Origin{Origin: &playv1.SpellOrigin{Col: origin, Row: 5}},
	})))
	for _, p := range s.options(s.t, w.master).GetPendingDamages() { // the players may not see who was hit
		if p.GetStatus() == playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_AWAITING_ROLL {
			_, _ = w.master.combat.RollDamage(ctx, rq(&playv1.RollDamageRequest{ // one roll covers the area: a later one is refused
				CampaignId: w.campaign, EncounterId: s.encounter, PendingDamageId: p.GetId(), IdempotencyKey: newKey(), Roll: &playv1.RollDamageRequest_RollInApp{RollInApp: true},
			}))
		}
	}
	s.goOn(s.t)
}

// lateAnswer has the master answer the kept save, and returns the concentration save its damage opens.
func (s waitedScene) lateAnswer() *playv1.ReactionWindow {
	s.t.Helper()
	windows := s.read().GetReactionWindows()
	i := slices.IndexFunc(windows, func(rw *playv1.ReactionWindow) bool {
		return rw.GetKind() == playv1.ReactionKind_REACTION_KIND_LEGENDARY_RESISTANCE
	})
	if i < 0 {
		s.t.Fatal("no kept save waits for the master")
	}
	must(s.w.master.combat.AnswerReaction(s.t.Context(), rq(&playv1.AnswerReactionRequest{
		CampaignId: s.w.campaign, EncounterId: s.encounter, WindowId: windows[i].GetId(), IdempotencyKey: newKey(), Answer: playv1.ReactionChoice_REACTION_CHOICE_PASS,
	})))
	save := s.concentrationSave(s.t)
	s.exec(`UPDATE reaction_windows SET trigger = jsonb_set(trigger, '{taken}', '100') WHERE id = $1`, save.GetId())
	return save
}

// resolve answers the concentration save: kept by the master's word, or failed with a 1.
func (s waitedScene) resolve(window string, keep bool) {
	s.t.Helper()
	req := &playv1.ResolveConcentrationSaveRequest{
		CampaignId: s.w.campaign, EncounterId: s.encounter, WindowId: window, IdempotencyKey: newKey(),
		Roll: &playv1.ResolveConcentrationSaveRequest_D20Face{D20Face: 1},
	}
	if keep {
		req.Roll = &playv1.ResolveConcentrationSaveRequest_Keep{Keep: true}
	}
	if res := must(s.w.master.combat.ResolveConcentrationSave(s.t.Context(), rq(req))); res.GetResult().GetKept() != keep {
		s.t.Fatalf("the save was kept = %v, want %v", res.GetResult().GetKept(), keep)
	}
}

func (c waitedCase) run(t *testing.T) waitedRead {
	t.Helper()
	s := waitedScene{newQuietSaveTable(t, false), t}
	s.place(c)
	s.castArea(c)
	var save *playv1.ReactionWindow
	if c.reached {
		save = s.lateAnswer()
	}
	if c.at.hidden {
		s.show()
	}
	if c.at.litNow {
		s.light(mapsv1.LightLevel_LIGHT_LEVEL_BRIGHT)
	}
	w := s.w
	out := waitedRead{hints: map[string][]string{}}
	for _, other := range s.read().GetCombatants() {
		if other.GetId() == s.dragon {
			out.dragon = other.GetLabel()
		}
	}
	got := w.hiddenOnlyEvents(func() {
		out.before, _ = s.logsAndScreen(t)
		if save != nil {
			s.resolve(save.GetId(), c.keep)
		}
		out.read, out.ended = s.logsAndScreen(t) // the reads are made with the session open
	})
	for _, p := range []*person{w.ana, w.caio} {
		for _, line := range got[p.name] {
			kind, _, _ := strings.Cut(line, " ")
			out.hints[p.name] = append(out.hints[p.name], kind)
		}
	}
	return out
}

// check compares what a case gave with its twin, whose area does not reach the creature.
func (c waitedCase) check(t *testing.T, got, twin waitedRead) {
	t.Helper()
	ends := c.holding && !c.keep // the effect on Toren ends, which everybody reads
	for _, who := range []string{"Ana", "Caio"} {
		c.checkPlayer(t, who, got, twin)
	}
	for who, before := range got.before {
		after := got.read[who]
		if ends { // the line of the end moves the number the log is read from
			before, after = waitedSeq.ReplaceAllString(before, ""), waitedSeq.ReplaceAllString(after, "")
		}
		if after != before {
			t.Errorf("%s reads the answer:\n--- before\n%s\n--- after\n%s", who, before, after)
		}
	}
	if log, want := waitedScreen.FindString(got.read["screen"]), waitedScreen.FindString(twin.read["screen"]); log == "" || log != want {
		t.Errorf("the table screen reads the log %s, want %s", log, want)
	}
}

// checkPlayer compares one player's hints, ended lines and log.
func (c waitedCase) checkPlayer(t *testing.T, who string, got, twin waitedRead) {
	t.Helper()
	want, lines := slices.Clone(twin.hints[who]), []string(nil)
	if c.holding && !c.keep {
		want = append(want, "encounter_changed")
		lines = []string{""}
		if c.at.hidden || c.at.litNow { // the line of the end names a creature that is in sight
			lines[0] = got.dragon
		}
	}
	if !slices.Equal(got.hints[who], want) {
		t.Errorf("%s hears %v, want %v", who, got.hints[who], want)
	}
	if names := got.ended[who]; !slices.Equal(names, lines) {
		t.Errorf("%s reads the lines of an ended effect by %q, want %q", who, names, lines)
	}
	if log, other := waitedSeq.ReplaceAllString(got.read[who], ""), waitedSeq.ReplaceAllString(twin.read[who], ""); log != other {
		t.Errorf("%s reads the log:\n%s\n--- the twin\n%s", who, log, other)
	}
}

// compare compares the kept and the failed answer of one setting with the twin of both.
func (c waitedCase) compare(t *testing.T) {
	t.Helper()
	twin := c.run(t)
	for name, keep := range map[string]bool{"kept": true, "failed": false} {
		t.Run(name, func(t *testing.T) {
			answered := c
			answered.reached, answered.keep = true, keep
			answered.check(t, answered.run(t), twin)
		})
	}
}

func TestTheAnswerOfASaveThatWaited(t *testing.T) {
	for _, at := range []waitedSetting{
		{name: "marked hidden", hidden: true},
		{name: "on a fog map", fog: true},
		{name: "on a fog map lit later", fog: true, litNow: true},
	} {
		for _, holding := range []bool{false, true} {
			t.Run(at.name+", holding "+strconv.FormatBool(holding), waitedCase{at: at, holding: holding}.compare)
		}
	}
}
