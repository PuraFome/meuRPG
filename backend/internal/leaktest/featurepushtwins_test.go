package leaktest

import (
	"cmp"
	"maps"
	"regexp"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The push offer of a feature, read by two tables that differ only in what is hidden (#869): each audience reads, field by
// field, the whole combat (combatants and their squares, the turn order, offers, windows, the wait, zones), its log, its options
// (with the damages that wait), the refusal of an answer, the screen and the events of the streams. Only ids, times, revisions and the two session counters (sessionSeq of an event, lastSeq of the log) are normalised.

const (
	npcPusherName = "Vulto Zorvak4321"
	// The other hidden enemy of the unseen push: another name for it and for its feature.
	otherPusherName  = "Sombra Quorin8765"
	otherFeatureName = "Arrasto Quorin8765"
)

// readCounters are sessionSeq and lastSeq, the session's counters: a write moves them whether or not a player may see it (a
// hidden move, the save of Toren's sheet that gives him the race), and what they may tell is the matter of their own rows in
// seq_test.go (TestAHiddenWriteMovesThePlayersNumberAndNothingElse, TestAPlayersSinceSeqAnswerIgnoresWhatTheyCannotSee).
var readCounters = regexp.MustCompile(`"(sessionSeq|lastSeq)":\s*"?\d+"?`)

// pushTwin is one of the two tables: what is built before the combat, and what happens in it.
type pushTwin struct {
	toren, npc bool // Toren has the feature; the master's enemy next to him is the one that attacks
	plain      bool // the enemy that attacks is a human, with no feature
	npcHidden  bool // the enemy that attacks is hidden before its hit, and no player reads it
	pusher     string
	feature    string // the name of the enemy's feature
	// twice gives Toren two attacks an action and frequency to his rider: arrange makes the first hit.
	twice     bool
	frequency string
	// atHit, if set, replaces the damage of the hit, and its events are read; earlier is then the offer asked about.
	atHit   func(t *testing.T, rt *rollsTable, pending string)
	earlier *string
	arrange func(t *testing.T, rt *rollsTable)
	act     func(t *testing.T, rt *rollsTable, offer string)
}

// run plays the hit and reads the table after act. read is what each reader's calls answer, followed by the events the
// streams carried during act; calls is the answers alone, for two tables whose writes, and so whose events, differ.
func (tw pushTwin) run(t *testing.T) (read, calls map[string]string) {
	t.Helper()
	npc := new(string)
	rt := newRollsTableWith(t, func(rt *rollsTable) { *npc = tw.build(rt) })
	rt.nameCombatant(*npc, tw.pusherName())
	rt.move(t, tw.pusherName(), 4, 4)
	if tw.npc && !tw.npcHidden { // an NPC joins the combat hidden
		rt.setHidden(t, tw.pusherName(), false)
	}
	if tw.arrange != nil {
		tw.arrange(t, rt)
	}
	before := tw.hitLines(rt)
	pending := tw.hit(t, rt)
	tw.requireHitRead(t, rt, before)
	if tw.atHit == nil {
		tw.damageHit(t, rt, pending)
	}
	events := rt.hiddenOnlyEvents(func() {
		calls = tw.playAndRead(t, rt, pending)
		if tw.npc { // nothing done to an enemy's offer takes its hit's line back
			tw.requireHitRead(t, rt, before)
		}
	})
	return normalizedPushReads(withEvents(calls, events)), normalizedPushReads(calls)
}

// hitLines counts, for each reader of the twin, the lines of an attack like the hit's: by its attacker on its target.
func (tw pushTwin) hitLines(rt *rollsTable) map[*person]int {
	attacker, target := labelToren, "Esqueleto"
	if tw.npc {
		attacker, target = tw.pusherName(), labelToren
	}
	out := map[*person]int{}
	for p := range tw.readers(rt) {
		out[p] = 0
		for _, r := range rt.logOf(p).GetRounds() {
			for _, en := range r.GetEntries() {
				if en.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_ATTACK && en.GetActorId() == rt.ids[attacker] && en.GetTargetId() == rt.ids[target] {
					out[p]++
				}
			}
		}
	}
	return out
}

// requireHitRead is the positive control of the reads: each player reads the hit's line, one more than before the hit.
// Without it two tables may compare equal because neither shows anything. A hidden enemy's hit is no player's to read.
func (tw pushTwin) requireHitRead(t *testing.T, rt *rollsTable, before map[*person]int) {
	t.Helper()
	if tw.npcHidden {
		return
	}
	for p, got := range tw.hitLines(rt) {
		if got != before[p]+1 {
			t.Errorf("%s reads %d lines of the hit, want %d: the positive control", p.name, got, before[p]+1)
		}
	}
}

// nameCombatant keeps the combatant of the character under the label.
func (rt *rollsTable) nameCombatant(characterID, label string) {
	for _, c := range rt.encounterOf(rt.master).GetCombatants() {
		if c.GetCharacterId() == characterID {
			rt.ids[label] = c.GetId()
		}
	}
}

// playAndRead is the part whose events are read: the damage that atHit replaces, the offer, act and the reads.
func (tw pushTwin) playAndRead(t *testing.T, rt *rollsTable, pending string) map[string]string {
	t.Helper()
	if tw.atHit != nil {
		tw.atHit(t, rt, pending)
	}
	offer := tw.offerOf(t, rt)
	if tw.act != nil {
		tw.act(t, rt, offer)
	}
	return rt.pushReads(t, offer, tw.readers(rt))
}

// withEvents is each reader's calls followed by the events that reader heard.
func withEvents(calls map[string]string, events map[string][]string) map[string]string {
	out := maps.Clone(calls)
	for name, lines := range events {
		if _, asked := out[name]; asked {
			out[name] += strings.Join(lines, "\n")
		}
	}
	return out
}

// normalizedPushReads takes the revision, the session's counters, the ids and the times out of the reads.
func normalizedPushReads(reads map[string]string) map[string]string {
	out := map[string]string{}
	for name, s := range reads {
		s = readRevision.ReplaceAllString(s, `"revision":0`)
		out[name] = normalizeRead(readCounters.ReplaceAllString(s, `"$1":"0"`))
	}
	return out
}

// build makes the second map, Toren's feature and the enemy, and returns the enemy's character.
func (tw pushTwin) build(rt *rollsTable) string {
	// The second map is the marker that closes the events read (hiddenOnlyEvents).
	image := rt.master.upload(rt.campaign, "marca.png", pngOf(240, 160, 4))
	rt.map2 = must(rt.master.maps.CreateMap(rt.t.Context(), rq(&mapsv1.CreateMapRequest{CampaignId: rt.campaign, Name: "Marca", ImageId: image}))).GetMap().GetId()
	switch {
	case tw.twice:
		rt.twoAttackPusher(tw.frequency)
	case tw.toren:
		rt.featurePushRace()
	default:
		rt.inertRace()
	}
	key := rt.enemyRace(tw.npc && !tw.plain, cmp.Or(tw.feature, featurePushName))
	npc := must(rt.master.characters.CreateCharacter(rt.t.Context(), rq(&charactersv1.CreateCharacterRequest{
		CampaignId: rt.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: tw.pusherName(),
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 16, Dexterity: 14, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 10},
			RaceKey:    key, Classes: []*charactersv1.ClassLevel{{ClassKey: "class:barbarian", Level: 3}}, WeaponKeys: []string{dagger},
		}}},
	}))).GetCharacter()
	rt.more = append(rt.more, &playv1.Participant{CharacterId: npc.GetId()})
	return npc.GetId()
}

func (tw pushTwin) pusherName() string { return cmp.Or(tw.pusher, npcPusherName) }

// hit is the attack that lands, and the damage it left waiting.
func (tw pushTwin) hit(t *testing.T, rt *rollsTable) string {
	t.Helper()
	if !tw.npc {
		return rt.torenHits(t)
	}
	rt.toTurn(tw.pusherName())
	if tw.npcHidden {
		rt.hide(t, tw.pusherName())
	}
	faces := []int32{19}
	if tw.npcHidden { // a hidden attacker has advantage against Toren
		faces = []int32{19, 19}
	}
	return rt.mustAttack(rt.master, tw.pusherName(), dagger, labelToren, faces, nil).GetPendingDamage().GetId()
}

// damageHit rolls the damage of the hit; an enemy's is applied too.
func (tw pushTwin) damageHit(t *testing.T, rt *rollsTable, pending string) {
	t.Helper()
	if !tw.npc {
		rt.torenDamages(t, rt.caio, pending)
		return
	}
	rt.dice.ScriptFor(t, 4)
	rt.damage(rt.master, pending, func(r *playv1.RollDamageRequest) {
		r.ExtrasChosen, r.Roll = true, &playv1.RollDamageRequest_RollInApp{RollInApp: true}
	})
	must(rt.master.combat.ApplyPendingDamage(t.Context(), rq(&playv1.ApplyPendingDamageRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), PendingDamageId: pending, IdempotencyKey: newKey(),
	})))
}

// offerOf is the last offer the master reads, of as many as the table must have opened; with none, the earlier one the
// table was given, or one that does not exist.
func (tw pushTwin) offerOf(t *testing.T, rt *rollsTable) string {
	t.Helper()
	want := 0
	switch {
	case tw.atHit != nil:
	case tw.twice:
		want = 2
	case tw.toren || (tw.npc && !tw.plain):
		want = 1
	}
	offers := rt.featureOffersOf(rt.master)
	if len(offers) != want {
		t.Fatalf("the master reads %d offers, want %d: the positive control", len(offers), want)
	}
	switch {
	case want > 0:
		return offers[want-1].GetId()
	case tw.earlier != nil:
		return *tw.earlier
	}
	return newKey()
}

// readers are the players whose reads are compared. In the table with two offers Caio has one of his own still open in one
// of the twins, so only Ana and the screen are.
func (tw pushTwin) readers(rt *rollsTable) map[*person]string {
	if tw.twice {
		return map[*person]string{rt.ana: labelPens}
	}
	return map[*person]string{rt.caio: labelToren, rt.ana: labelPens}
}

func (rt *rollsTable) torenHits(t *testing.T) string {
	t.Helper()
	rt.toTurn(labelToren)
	return rt.mustAttack(rt.caio, labelToren, dagger, "Esqueleto", []int32{19}, nil).GetPendingDamage().GetId()
}

func (rt *rollsTable) torenDamages(t *testing.T, p *person, pending string) {
	t.Helper()
	rt.dice.ScriptFor(t, 4, 1)
	rt.damage(p, pending, func(r *playv1.RollDamageRequest) {
		r.ExtrasChosen, r.Roll = true, &playv1.RollDamageRequest_RollInApp{RollInApp: true}
	})
}

// pushReads is what each audience reads: the players, and the table screen. The master is each scenario's positive control.
func (rt *rollsTable) pushReads(t *testing.T, offer string, players map[*person]string) map[string]string {
	t.Helper()
	text := func(m proto.Message) string {
		body, err := protojson.Marshal(m)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		return string(body) + "\n"
	}
	out := map[string]string{}
	for p, label := range players {
		out[p.name] = text(rt.encounterOf(p)) + text(rt.logOf(p)) + text(rt.optionsOf(p, label)) + rt.refusalOf(t, p, offer) + "\n"
	}
	screen := must(rt.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: rt.campaign})))
	out["screen"] = text(screen.GetStage().GetCombat())
	return out
}

// enemyRace is the race of the master's enemy: the one that pushes, or the same with a trait that does nothing.
func (rt *rollsTable) enemyRace(pushes bool, feature string) string {
	if !pushes {
		return rt.tableRaceOf(enemyRaceName, inertTraitName, nil)
	}
	return rt.tableRaceOf(enemyRaceName, feature, pushEffects("each_hit"))
}

func (rt *rollsTable) hide(t *testing.T, label string) {
	t.Helper()
	rt.setHidden(t, label, true)
}

func (rt *rollsTable) setHidden(t *testing.T, label string, hidden bool) {
	t.Helper()
	must(rt.master.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[label], Hidden: hidden, IdempotencyKey: newKey(),
	})))
}

func (rt *rollsTable) answerPush(t *testing.T, p *person, offer string, choice playv1.HitRiderChoice) {
	t.Helper()
	if choice == playv1.HitRiderChoice_HIT_RIDER_CHOICE_PUSH { // a dismissal rolls no save
		rt.dice.ScriptFor(t, 20, featureSaveFace)
	}
	must(p.combat.UseHitRider(t.Context(), rq(&playv1.UseHitRiderRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), RiderId: offer, Choice: choice, IdempotencyKey: newKey(),
	})))
}

func samePushReads(t *testing.T, with, without map[string]string, who ...string) {
	t.Helper()
	for _, name := range who {
		if with[name] != without[name] {
			t.Errorf("%s reads the two tables differently:\n--- with\n%s\n--- without\n%s", name, with[name], without[name])
		}
	}
}

// A dismissed offer of the master's enemy reads to the players as a hit that offered nothing.
func TestADismissedOfferOfAnEnemyReadsAsNoOffer(t *testing.T) {
	var with, without map[string]string
	t.Run("with the offer", func(t *testing.T) {
		with, _ = pushTwin{npc: true, act: func(t *testing.T, rt *rollsTable, offer string) {
			t.Helper()
			rt.answerPush(t, rt.master, offer, playv1.HitRiderChoice_HIT_RIDER_CHOICE_DECLINE)
		}}.run(t)
	})
	t.Run("without", func(t *testing.T) { without, _ = pushTwin{}.enemy().run(t) })
	samePushReads(t, with, without, "Caio", "Ana", "screen")
}

// enemy is the twin whose enemy attacks but has no feature.
func (tw pushTwin) enemy() pushTwin {
	tw.npc, tw.plain = true, true
	return tw
}

// requireAt fails unless the master reads the combatant on the square.
func (rt *rollsTable) requireAt(t *testing.T, label string, col, row int32) {
	t.Helper()
	if c := rt.combatantOf(rt.master, label); c.GetCol() != col || c.GetRow() != row {
		t.Errorf("%s is at (%d,%d), want (%d,%d): the positive control", label, c.GetCol(), c.GetRow(), col, row)
	}
}

// A hidden creature that stops a push reads as a wall that stops it at the same square.
func TestAHiddenCreatureThatStopsAPushReadsAsAWall(t *testing.T) {
	push := func(t *testing.T, rt *rollsTable, offer string) {
		t.Helper()
		rt.answerPush(t, rt.caio, offer, playv1.HitRiderChoice_HIT_RIDER_CHOICE_PUSH)
		rt.requireAt(t, "Esqueleto", 5, 5)
		if lines := rt.saveLines(rt.master); len(lines) != 1 || !lines[0].GetHitRider().GetPushStopped() {
			t.Errorf("the master reads %v, want a push that was stopped: the positive control", lines)
		}
	}
	var creature, wall map[string]string
	t.Run("a hidden creature", func(t *testing.T) {
		creature, _ = pushTwin{toren: true, act: push, arrange: func(t *testing.T, rt *rollsTable) { t.Helper(); rt.move(t, "EscondidoB", 6, 5) }}.run(t)
	})
	t.Run("a wall", func(t *testing.T) {
		wall, _ = pushTwin{toren: true, act: push, arrange: func(t *testing.T, rt *rollsTable) {
			t.Helper()
			// EscondidoB leaves Pensantus's side, as in the creature's table: a hidden enemy beside a shooter gives
			// disadvantage with no source named.
			rt.move(t, "EscondidoB", 20, 2)
			rt.paint(rt.fogMap, mapsv1.MapLayer_MAP_LAYER_WALL, 1, [][2]int32{{6, 5}})
		}}.run(t)
	})
	samePushReads(t, creature, wall, "Caio", "Ana", "screen")
}

// unseenPush is the twin where a hidden enemy, so named and with a feature so named, pushes Toren by the master's answer.
func unseenPush(pusher, feature string) pushTwin {
	return pushTwin{
		npc: true, npcHidden: true, pusher: pusher, feature: feature, arrange: leaveThePushedSquare,
		act: func(t *testing.T, rt *rollsTable, offer string) {
			t.Helper()
			rt.answerPush(t, rt.master, offer, playv1.HitRiderChoice_HIT_RIDER_CHOICE_PUSH)
			rt.requireAt(t, labelToren, 2, 6)
			if !strings.Contains(rt.logOf(rt.master).String(), feature) {
				t.Errorf("the master reads no %q: the positive control", feature)
			}
		},
	}
}

// unseenHitMovedByHand is the table without the push: the hidden enemy has no feature, and the master moves Toren to the
// same square by hand. A placement on another's turn is no line of the log.
func unseenHitMovedByHand() pushTwin {
	return pushTwin{
		npcHidden: true, arrange: leaveThePushedSquare,
		act: func(t *testing.T, rt *rollsTable, _ string) {
			t.Helper()
			rt.move(t, labelToren, 2, 6)
			rt.requireAt(t, labelToren, 2, 6)
		},
	}.enemy()
}

// leaveThePushedSquare takes EscondidoA from the square Toren is pushed to: one diagonal square, 10 ft in a straight line.
func leaveThePushedSquare(t *testing.T, rt *rollsTable) {
	t.Helper()
	rt.move(t, "EscondidoA", 20, 14)
}

// A push by an unseen enemy reads the same whatever the enemy and its feature are called, names neither, and reads as
// the same move by the master's hand. The stream events are compared between the two pushes alone: a push and a placement
// are different writes.
func TestAPushByAnUnseenEnemyNamesItToNoPlayer(t *testing.T) {
	var one, oneCalls, other, handCalls map[string]string
	t.Run("one enemy", func(t *testing.T) { one, oneCalls = unseenPush(npcPusherName, featurePushName).run(t) })
	t.Run("another", func(t *testing.T) { other, _ = unseenPush(otherPusherName, otherFeatureName).run(t) })
	t.Run("by the master's hand", func(t *testing.T) { _, handCalls = unseenHitMovedByHand().run(t) })
	samePushReads(t, one, other, "Caio", "Ana", "screen")
	samePushReads(t, oneCalls, handCalls, "Caio", "Ana", "screen")
	for name, s := range one {
		if strings.Contains(s, "Zorvak4321") {
			t.Errorf("%s reads the unseen enemy or its feature:\n%s", name, s)
		}
	}
}

// An offer that ended, or whose target was hidden, reads to every player and the screen as a hit that offered nothing.
func TestAnEndedOfferReadsAsNoOffer(t *testing.T) {
	for name, act := range map[string]func(*testing.T, *rollsTable){
		"the undo of its hit":        func(t *testing.T, rt *rollsTable) { t.Helper(); rt.undoLast(t) },
		"the turn":                   func(t *testing.T, rt *rollsTable) { t.Helper(); rt.endTurn(rt.caio) },
		"the target hidden after it": func(t *testing.T, rt *rollsTable) { t.Helper(); rt.hide(t, "Esqueleto") },
	} {
		t.Run(name, func(t *testing.T) {
			step := func(t *testing.T, rt *rollsTable, _ string) { t.Helper(); act(t, rt) }
			sameAsNoOffer(t, pushTwin{toren: true, act: step}, pushTwin{act: step})
		})
	}
	t.Run("the turn of an enemy, whose target is a player's", func(t *testing.T) {
		sameAsNoOffer(t, pushTwin{npc: true, act: endTheEnemysOfferedTurn}, pushTwin{act: endTheMastersTurn}.enemy())
	})
}

func endTheMastersTurn(t *testing.T, rt *rollsTable, _ string) {
	t.Helper()
	rt.endTurn(rt.master)
}

// endTheEnemysOfferedTurn ends the turn of the enemy whose offer the master reads open before it, and closed after it: no
// player ever reads it, so their reads alone would not tell that it ended.
func endTheEnemysOfferedTurn(t *testing.T, rt *rollsTable, offer string) {
	t.Helper()
	if got := rt.featureOffersOf(rt.master); len(got) != 1 || got[0].GetId() != offer {
		t.Errorf("the master reads %v before the turn ends, want the offer: the positive control", got)
	}
	endTheMastersTurn(t, rt, offer)
	if got := rt.featureOffersOf(rt.master); len(got) != 0 {
		t.Errorf("the master reads %v after the turn ended, want none", got)
	}
}

// sameAsNoOffer runs the twin with the offer and the one without it and compares every reader.
func sameAsNoOffer(t *testing.T, offered, none pushTwin) {
	t.Helper()
	var with, without map[string]string
	t.Run("with the offer", func(t *testing.T) { with, _ = offered.run(t) })
	t.Run("without", func(t *testing.T) { without, _ = none.run(t) })
	samePushReads(t, with, without, "Caio", "Ana", "screen")
}

// A target hidden before the damage opens no offer, and reads as in the table whose hit never offers one. Each table had a
// hit a turn earlier, and the offer of that one, ended, is refused like one that does not exist.
func TestATargetHiddenAtTheHitOpensNoOffer(t *testing.T) {
	hidden := func(toren bool) pushTwin {
		earlier := new(string)
		return pushTwin{
			toren: toren, earlier: earlier,
			arrange: func(t *testing.T, rt *rollsTable) { t.Helper(); *earlier = rt.earlierOffer(t, toren) },
			atHit: func(t *testing.T, rt *rollsTable, pending string) {
				t.Helper()
				rt.hide(t, "Esqueleto")
				before := rt.combatantOf(rt.master, "Esqueleto").GetHitPointsCurrent()
				rt.torenDamages(t, rt.master, pending)
				if after := rt.combatantOf(rt.master, "Esqueleto").GetHitPointsCurrent(); after >= before {
					t.Errorf("the skeleton has %d hit points after %d: the damage did not land", after, before)
				}
			},
		}
	}
	var with, without map[string]string
	t.Run("with the feature", func(t *testing.T) { with, _ = hidden(true).run(t) })
	t.Run("without", func(t *testing.T) { without, _ = hidden(false).run(t) })
	samePushReads(t, with, without, "Caio", "Ana", "screen")
}

// earlierOffer is a hit of Toren's in an earlier turn, and the id of its offer, which ended with the turn; a table with no
// feature has none, and gives an id that does not exist.
func (rt *rollsTable) earlierOffer(t *testing.T, offered bool) string {
	t.Helper()
	rt.torenDamages(t, rt.caio, rt.torenHits(t))
	id := newKey()
	if offered {
		offers := rt.featureOffersOf(rt.master)
		if len(offers) != 1 {
			t.Fatalf("the master reads %d offers of the earlier hit, want one: the positive control", len(offers))
		}
		id = offers[0].GetId()
	}
	rt.endTurn(rt.caio)
	return id
}

// The other offer that a once-a-turn push closes reads to the other player and the screen as the one a push of every hit
// leaves open.
func TestAOnceATurnCloseReadsAsNoClose(t *testing.T) {
	answer := func(left int) func(*testing.T, *rollsTable, string) {
		return func(t *testing.T, rt *rollsTable, _ string) {
			t.Helper()
			rt.answerPush(t, rt.caio, rt.featureOffersOf(rt.master)[0].GetId(), playv1.HitRiderChoice_HIT_RIDER_CHOICE_PUSH)
			rt.requireAt(t, "Esqueleto", 6, 5)
			if got := rt.featureOffersOf(rt.master); len(got) != left {
				t.Errorf("the master reads %d offers after the answer, want %d: the positive control", len(got), left)
			}
		}
	}
	first := func(t *testing.T, rt *rollsTable) { t.Helper(); rt.torenDamages(t, rt.caio, rt.torenHits(t)) }
	var closed, open map[string]string
	t.Run("once a turn", func(t *testing.T) {
		closed, _ = pushTwin{toren: true, twice: true, frequency: "once_per_turn", arrange: first, act: answer(0)}.run(t)
	})
	t.Run("each hit", func(t *testing.T) {
		open, _ = pushTwin{toren: true, twice: true, frequency: "each_hit", arrange: first, act: answer(1)}.run(t)
	})
	samePushReads(t, closed, open, "Ana", "screen")
}
