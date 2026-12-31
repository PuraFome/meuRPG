package play

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Who the master takes out of a running fight keeps the name in every line the table already read (#1909).

// leftFight is a running fight with lines of several kinds, and who the master takes out of it.
type leftFight struct {
	a   *armed
	e   *playv1.Encounter
	who string
}

// readers are the members whose log is read before and after.
func (a *armed) readers() map[string]*user {
	return map[string]*user{"the master": a.master, "Caio": a.caio, "Ana": a.ana, "Bia": a.bia}
}

// entriesOf are the log's entries as u reads them, without the undo's flag: a removal closes the undo.
func (a *armed) entriesOf(t *testing.T, u *user, e *playv1.Encounter) []*playv1.CombatLogEntry {
	t.Helper()
	var out []*playv1.CombatLogEntry
	for _, r := range a.log(t, u, e).GetRounds() {
		for _, en := range r.GetEntries() {
			en.Undoable = false
			out = append(out, en)
		}
	}
	return out
}

// wantTheSameLinesAfterRemoving takes who out and holds every reader's earlier lines to what they read before.
func (a *armed) wantTheSameLinesAfterRemoving(t *testing.T, e *playv1.Encounter, who string) {
	t.Helper()
	a.wantTheSameLinesAfter(t, e, who, func() { a.mustRemove(t, e, who) })
}

// wantTheSameLinesAfter is the same for any road by which who leaves the fight.
func (a *armed) wantTheSameLinesAfter(t *testing.T, e *playv1.Encounter, who string, leave func()) {
	t.Helper()
	before := map[string][]*playv1.CombatLogEntry{}
	for name, u := range a.readers() {
		before[name] = a.entriesOf(t, u, e)
	}
	named := func(en *playv1.CombatLogEntry) bool { return en.GetActorLabel() == who || en.GetTargetLabel() == who }
	if !slices.ContainsFunc(before["the master"], named) {
		t.Fatalf("no line of the master's names %s: the fight shows nothing", who)
	}
	leave()
	for name, u := range a.readers() {
		// What the removal itself wrote is new: that they left, and the effects that ended on them.
		after := slices.DeleteFunc(a.entriesOf(t, u, e), func(en *playv1.CombatLogEntry) bool {
			return !slices.ContainsFunc(before[name], func(b *playv1.CombatLogEntry) bool { return b.GetId() == en.GetId() })
		})
		if !slices.EqualFunc(before[name], after, func(x, y *playv1.CombatLogEntry) bool { return proto.Equal(x, y) }) {
			t.Errorf("%s reads, after %s left:\n%s\nwant as before:\n%s", name, who, entryList(after), entryList(before[name]))
		}
	}
}

func entryList(es []*playv1.CombatLogEntry) string {
	var out []string
	for _, e := range es {
		out = append(out, fmt.Sprintf("  %v", e))
	}
	return strings.Join(out, "\n")
}

// npcLeftFight is a fight where the NPC that leaves attacks Pensantus, who casts Escudo, moves, is hurt, gets an effect with
// Toren and, when the players see it, is hit by a spell on two targets and by Toren.
func npcLeftFight(t *testing.T, hidden bool) leftFight {
	t.Helper()
	a := newCasters(t)
	who, other, rolls, reveal := "Capitão Goblin", "Goblin", []int{20, 1}, []string{"Capitão Goblin", "Goblin"}
	if hidden {
		who, other, rolls, reveal = "Goblin", "Capitão Goblin", []int{1, 20}, []string{"Capitão Goblin"}
	}
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.capitao.GetId()}, {CharacterId: a.goblin.GetId()}},
		npcRolls: rolls, reveal: reveal,
		players: map[string]int32{"Pensantus": 10, "Toren": 9, "Brisa": 8},
		at:      map[string][2]int32{"Pensantus": {5, 5}, "Toren": {5, 4}, "Brisa": {8, 8}, who: {4, 4}, other: {12, 8}},
	})
	face := d20(9)
	if hidden {
		face = func(r *playv1.RollAttackRequest) { r.Roll, r.D20Faces = nil, []int32{9, 9} } // an unseen attacker rolls two
	}
	hit := a.mustAttack(t, a.master, e, who, sword, "Pensantus", face)
	if _, err := a.useReaction(t, a.ana, e, hit.GetPendingDamage().GetId(), slotOfLevel(1)); err != nil {
		t.Fatalf("UseReaction() error = %v", err)
	}
	a.put(t, who, 4, 5)
	if _, err := a.adjustHP(t, e, who, damageHP(1)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	a.mustAddEffect(t, e, "spell:longstrider", []string{who, "Toren"}, a.rounds(t, 10, "Toren"))
	a.turnOf(t, "Pensantus")
	targets := []*playv1.SpellTarget{darts(a, t, other, 3)}
	if !hidden {
		targets = []*playv1.SpellTarget{darts(a, t, who, 2), darts(a, t, other, 1)}
	}
	cast := a.mustCast(t, a.ana, e, "Pensantus", magicMissileSpell, slotOfLevel(1), targets, noCastRoll)
	a.h.roller.queue(2, 2, 2)
	for _, p := range cast.GetCast().GetPendingDamages() {
		a.mustDamage(t, a.ana, e, p.GetId(), inAppDamage)
	}
	if !hidden {
		e = a.turnOf(t, "Toren")
		swing := a.mustAttack(t, a.caio, e, "Toren", battleaxe, who, d20(15))
		a.h.roller.queue(3)
		a.mustDamage(t, a.caio, e, swing.GetPendingDamage().GetId(), inAppDamage)
	}
	return leftFight{a, a.get(t, a.master), who}
}

// characterLeftFight is a fight where a character leaves with two wolves.
func characterLeftFight(t *testing.T) leftFight {
	t.Helper()
	a := newSummoners(t)
	a.give(t, a.pens, "monster:wolf", "Presa")
	a.give(t, a.pens, "monster:wolf", "Garra")
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{1}, reveal: []string{"Goblin"},
		players: map[string]int32{"Pensantus": 20, "Presa": 18, "Garra": 16, "Toren": 12, "Sálvia": 2},
		at:      map[string][2]int32{"Pensantus": {3, 3}, "Presa": {5, 3}, "Goblin": {4, 3}, "Garra": {4, 4}, "Toren": {10, 3}, "Sálvia": {8, 8}},
	})
	a.put(t, "Pensantus", 3, 4)
	a.mustCast(t, a.ana, e, "Pensantus", magicMissileSpell, slotOfLevel(1), []*playv1.SpellTarget{darts(a, t, "Goblin", 3)}, noCastRoll)
	a.mustAddEffect(t, e, "spell:longstrider", []string{"Pensantus", "Presa", "Garra"}, a.rounds(t, 10, "Toren"))
	for _, wolf := range []string{"Presa", "Garra"} {
		e = a.turnOf(t, wolf)
		bite := a.mustAttack(t, a.ana, e, wolf, "monster:wolf#bite", "Goblin", func(r *playv1.RollAttackRequest) { r.D20Faces = []int32{2, 3} }) // Pack Tactics
		if bite.GetPendingDamage() != nil {
			t.Fatalf("%s's bite = %v, want a miss", wolf, bite.GetRoll())
		}
	}
	a.put(t, "Garra", 4, 5)
	return leftFight{a, a.get(t, a.master), "Pensantus"}
}

// mountLeftFight is a fight where the mount Toren rides is hurt, moved and given an effect.
func mountLeftFight(t *testing.T) leftFight {
	t.Helper()
	c := newCave(t)
	c.ridden(t)
	e := c.get(t, c.master)
	c.mustAttack(t, c.caio, e, "Toren", battleaxe, "Goblin 1", d20(1))
	if _, err := c.adjustHP(t, e, "Ogro", damageHP(2)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	c.mustAddEffect(t, e, "spell:longstrider", []string{"Ogro", "Toren"}, c.rounds(t, 10, "Toren"))
	return leftFight{c.armed, c.get(t, c.master), "Ogro"}
}

// fogLeftFight is a fight on a map with fog where the NPC is seen beside Toren, and then out of everybody's sight.
func fogLeftFight(t *testing.T) leftFight {
	t.Helper()
	f := newFogCave(t)
	f.fightInSeparateTurns(t)
	e := f.get(t, f.master)
	const who = "Capitão Goblin"
	hurt := func() {
		t.Helper()
		if _, err := f.adjustHP(t, e, who, damageHP(1)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
		}
	}
	f.mustMove(t, f.master, who, 7, 7)
	hurt()
	f.mustAttack(t, f.caio, e, "Toren", battleaxe, who, d20(1))
	f.mustMove(t, f.master, who, 12, 13)
	hurt()
	return leftFight{f.armed, f.get(t, f.master), who}
}

func TestRemovalKeepsTheNameInTheLinesAlreadyRead(t *testing.T) {
	t.Parallel()
	for name, fight := range map[string]func(*testing.T) leftFight{
		"an NPC in the open":        func(t *testing.T) leftFight { return npcLeftFight(t, false) },
		"a hidden NPC":              func(t *testing.T) leftFight { return npcLeftFight(t, true) },
		"a character and creatures": characterLeftFight,
		"a mounted steed":           mountLeftFight,
		"an NPC on a map with fog":  fogLeftFight,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := fight(t)
			f.a.wantTheSameLinesAfterRemoving(t, f.e, f.who)
		})
	}
}

// numbersAfter plays a fight of blows, takes out who is listed, ends the combat and the session, and returns the master's
// highlights of both, with the winners and rows in name order.
func numbersAfter(t *testing.T, out ...string) (combat, session []string) {
	t.Helper()
	a := newSummoners(t)
	a.give(t, a.pens, "monster:wolf", "Presa")
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}, {CharacterId: a.capitao.GetId()}},
		npcRolls: []int{1, 2}, reveal: []string{"Goblin", "Capitão Goblin"},
		players: map[string]int32{"Pensantus": 20, "Presa": 18, "Toren": 12, "Sálvia": 3},
		at:      map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Presa": {3, 4}, "Pensantus": {4, 4}, "Capitão Goblin": {10, 3}, "Sálvia": {8, 8}},
	})
	hit := func(attacker, key, target string, faces ...int) {
		t.Helper()
		e = a.turnOf(t, attacker)
		a.h.roller.queue(faces...)
		res := a.mustAttack(t, a.master, e, attacker, key, target, inAppRoll)
		if res.GetPendingDamage() == nil {
			t.Fatalf("%s's attack on %s = %v, want a hit", attacker, target, res.GetRoll())
		}
		d := a.mustDamage(t, a.master, e, res.GetPendingDamage().GetId(), inAppDamage).GetPendingDamage()
		if d.GetStatus() == playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_ROLLED {
			if _, err := a.settle(t, a.master, e, d.GetId(), true); err != nil {
				t.Fatalf("ApplyPendingDamage() error = %v", err)
			}
		}
	}
	hit("Toren", battleaxe, "Presa", 15, 2)
	hit("Goblin", sword, "Pensantus", 15, 2)
	hit("Pensantus", fireBolt, "Capitão Goblin", 18, 18, 6, 6)
	hit("Toren", battleaxe, "Goblin", 20, 8, 8)
	for _, who := range out {
		a.mustRemove(t, e, who)
	}
	a.endEncounter(t, e)
	combat = numberRows(a.mustHighlights(t, a.master, e).GetCharacters(), a.mustHighlights(t, a.master, e).GetCategories())
	listed, err := a.master.play.ListGameSessions(t.Context(), connect.NewRequest(&playv1.ListGameSessionsRequest{CampaignId: a.campaignID}))
	if err != nil {
		t.Fatalf("ListGameSessions() error = %v", err)
	}
	sum, err := a.summary(t, a.master, a.master.end(t, listed.Msg.GetGameSessions()[0]).GetId())
	if err != nil {
		t.Fatalf("GetSessionSummary() error = %v", err)
	}
	var players []*playv1.CharacterHighlights
	for _, p := range sum.GetPlayers() {
		players = append(players, p.GetHighlights())
	}
	return combat, numberRows(players, sum.GetCategories())
}

func numberRows(rows []*playv1.CharacterHighlights, cats []*playv1.HighlightCategory) []string {
	var out []string
	for _, h := range rows {
		out = append(out, fmt.Sprintf("%s dealt %d healed %d taken %d blows %d crits %d",
			h.GetName(), h.GetDamageDealt(), h.GetHealingDone(), h.GetDamageTaken(), h.GetFinalBlows(), h.GetCriticalHits()))
	}
	for _, c := range cats {
		var who []string
		for _, w := range c.GetWinners() {
			who = append(who, w.GetName())
		}
		slices.Sort(who)
		out = append(out, fmt.Sprintf("%s %d: %s", c.GetKind(), c.GetValue(), strings.Join(who, ", ")))
	}
	slices.Sort(out)
	return out
}

func TestRemovalLeavesTheNumbersAsIfNobodyLeft(t *testing.T) {
	t.Parallel()
	combat, session := numbersAfter(t)
	gotCombat, gotSession := numbersAfter(t, "Pensantus", "Goblin")
	if !slices.ContainsFunc(combat, func(s string) bool { return strings.HasPrefix(s, "Pensantus dealt") && !strings.Contains(s, "taken 0") }) {
		t.Fatalf("the numbers with nobody taken out = %q, want Pensantus with damage taken", combat)
	}
	if !slices.Equal(gotCombat, combat) {
		t.Errorf("highlights after the removals = %q, want %q", gotCombat, combat)
	}
	if !slices.Equal(gotSession, session) {
		t.Errorf("session summary after the removals = %q, want %q", gotSession, session)
	}
}

func TestRemovalInSetupWritesNoName(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3},
		players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1}, setup: true,
	})
	a.mustRemove(t, e, "Goblin")
	var payload string
	if err := a.h.pool.QueryRow(t.Context(), `SELECT payload::text FROM session_events WHERE encounter_id = $1 AND kind = 'combatant_removed'`, e.GetId()).Scan(&payload); err != nil {
		t.Fatalf("read the removal's event: %v", err)
	}
	if strings.Contains(payload, "Goblin") {
		t.Errorf("a removal in setup wrote %s, want no name", payload)
	}
}

func TestRemovalOfTheSameNameTwiceKeepsBoth(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.closeFight(t)
	a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(1))
	e = a.mustRemove(t, e, "Toren")
	e = a.mustJoinLate(t, e, a.toren)
	a.mustAddEffect(t, e, "spell:longstrider", []string{"Toren"}, a.rounds(t, 10, "Pensantus"))
	a.wantTheSameLinesAfterRemoving(t, e, "Toren")
	a.endEncounter(t, e)
	var torens int
	for _, c := range a.mustHighlights(t, a.master, e).GetCharacters() {
		if c.GetName() == "Toren" {
			torens++
		}
	}
	if torens != 1 {
		t.Errorf("rows of Toren in the highlights = %d, want 1", torens)
	}
}

func TestRemovalOfAHiddenNPCTellsAPlayerNothingSince(t *testing.T) {
	t.Parallel()
	f := npcLeftFight(t, true)
	before := f.a.log(t, f.a.caio, f.e)
	f.a.mustRemove(t, f.e, f.who)
	after := f.a.since(t, f.a.caio, f.e, before.GetLastSeq())
	if after.GetFull() || len(after.GetRounds()) != 0 || after.GetLastSeq() != before.GetLastSeq() {
		t.Errorf("since %d after a hidden NPC left = full %v, %v, last %d; want nothing", before.GetLastSeq(), after.GetFull(), after.GetRounds(), after.GetLastSeq())
	}
}

// TestACreatureItsOwnerSendsAwayKeepsTheNameInTheLinesAlreadyRead also holds that the dismissal writes no line that it left, and
// that one hidden by then (no call hides a player's creature: the row is written) names itself to no other player.
func TestACreatureItsOwnerSendsAwayKeepsTheNameInTheLinesAlreadyRead(t *testing.T) {
	t.Parallel()
	for name, hidden := range map[string]bool{"seen": false, "hidden": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := characterLeftFight(t)
			var wolf string
			if err := f.a.h.pool.QueryRow(t.Context(), `UPDATE combatants SET hidden = $2 WHERE id = $1 RETURNING creature_id`, f.a.id(t, "Presa"), hidden).Scan(&wolf); err != nil {
				t.Fatalf("find the wolf: %v", err)
			}
			f.a.wantTheSameLinesAfter(t, f.e, "Presa", func() { f.a.dismissCreatureAs(t, f.a.ana, wolf) })
			for reader, u := range f.a.readers() {
				f.wantDismissalUnsaid(t, reader, u, hidden && (u == f.a.caio || u == f.a.bia))
			}
		})
	}
}

// wantDismissalUnsaid requires that the reader's log has no line that somebody left and, when unnamed, not the wolf's name.
func (f leftFight) wantDismissalUnsaid(t *testing.T, reader string, u *user, unnamed bool) {
	t.Helper()
	lines := f.a.entriesOf(t, u, f.e)
	if slices.ContainsFunc(lines, func(en *playv1.CombatLogEntry) bool {
		return en.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_COMBATANT_LEFT
	}) {
		t.Errorf("%s reads that somebody left:\n%s\nwant no such line of a dismissal", reader, entryList(lines))
	}
	if unnamed && strings.Contains(entryList(lines), "Presa") {
		t.Errorf("%s reads the name of a hidden creature:\n%s", reader, entryList(lines))
	}
}
