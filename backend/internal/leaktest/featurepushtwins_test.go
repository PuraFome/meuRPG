package leaktest

import (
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
// field, the offers, the windows and the wait, its log, its options, the refusal of an answer, the screen and the events of the
// streams. Only ids, times, revisions and the two session counters (sessionSeq of an event, lastSeq of the log) are normalised.

const npcPusherName = "Vulto Zorvak4321"

// readCounters are sessionSeq and lastSeq, the session's counters: a write moves them whether or not a player may see it (a
// hidden move, the save of Toren's sheet that gives him the race), and what they may tell is the matter of their own rows in
// seq_test.go (TestAHiddenWriteMovesThePlayersNumberAndNothingElse, TestAPlayersSinceSeqAnswerIgnoresWhatTheyCannotSee).
var readCounters = regexp.MustCompile(`"(sessionSeq|lastSeq)":\s*"?\d+"?`)

// pushTwin is one of the two tables: what is built before the combat, and what happens in it.
type pushTwin struct {
	toren, npc bool // Toren has the feature; the master's enemy next to him is the one that attacks
	plain      bool // the enemy that attacks is a human, with no feature
	npcHidden  bool // the enemy that attacks is hidden before its hit
	arrange    func(t *testing.T, rt *rollsTable)
	act        func(t *testing.T, rt *rollsTable, offer string)
}

// run plays the hit and reads the table after act, with the events the streams carried during act.
func (tw pushTwin) run(t *testing.T) (read map[string]string, rt *rollsTable) {
	t.Helper()
	var npc *charactersv1.Character
	rt = newRollsTableWith(t, func(rt *rollsTable) {
		// The second map is the marker that closes the events read (hiddenOnlyEvents).
		image := rt.master.upload(rt.campaign, "marca.png", pngOf(240, 160, 4))
		rt.map2 = must(rt.master.maps.CreateMap(rt.t.Context(), rq(&mapsv1.CreateMapRequest{CampaignId: rt.campaign, Name: "Marca", ImageId: image}))).GetMap().GetId()
		if tw.toren {
			rt.featurePushRace()
		}
		key := rt.enemyRace(tw.npc && !tw.plain)
		npc = must(rt.master.characters.CreateCharacter(rt.t.Context(), rq(&charactersv1.CreateCharacterRequest{
			CampaignId: rt.campaign, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: npcPusherName,
			Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
				BaseScores: &rulesv1.AbilityScores{Strength: 16, Dexterity: 14, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 10},
				RaceKey:    key, Classes: []*charactersv1.ClassLevel{{ClassKey: "class:barbarian", Level: 3}}, WeaponKeys: []string{dagger},
			}}},
		}))).GetCharacter()
		rt.more = append(rt.more, &playv1.Participant{CharacterId: npc.GetId()})
	})
	m, caio := rt.master, rt.caio
	for _, c := range rt.encounterOf(m).GetCombatants() {
		if c.GetCharacterId() == npc.GetId() {
			rt.ids[npcPusherName] = c.GetId()
		}
	}
	rt.move(t, npcPusherName, 4, 4)
	if tw.arrange != nil {
		tw.arrange(t, rt)
	}
	if tw.npc {
		rt.toTurn(npcPusherName)
		if tw.npcHidden {
			rt.hide(t, npcPusherName)
		}
		hit := rt.mustAttack(m, npcPusherName, dagger, labelToren, []int32{19}, nil)
		rt.dice.ScriptFor(t, 4)
		rt.damage(m, hit.GetPendingDamage().GetId(), func(r *playv1.RollDamageRequest) {
			r.ExtrasChosen, r.Roll = true, &playv1.RollDamageRequest_RollInApp{RollInApp: true}
		})
		must(m.combat.ApplyPendingDamage(t.Context(), rq(&playv1.ApplyPendingDamageRequest{
			CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), PendingDamageId: hit.GetPendingDamage().GetId(), IdempotencyKey: newKey(),
		})))
	} else {
		rt.toTurn(labelToren)
		hit := rt.mustAttack(caio, labelToren, dagger, "Esqueleto", []int32{19}, nil)
		rt.dice.ScriptFor(t, 4, 1)
		rt.damage(caio, hit.GetPendingDamage().GetId(), func(r *playv1.RollDamageRequest) {
			r.ExtrasChosen, r.Roll = true, &playv1.RollDamageRequest_RollInApp{RollInApp: true}
		})
	}
	offer := newKey() // a table with no offer asks about one that does not exist
	if offers := rt.featureOffersOf(m); len(offers) == 1 {
		offer = offers[0].GetId()
	}
	events := rt.hiddenOnlyEvents(func() {
		if tw.act != nil {
			tw.act(t, rt, offer)
		}
		read = rt.pushReads(t, offer)
	})
	for name, lines := range events {
		read[name] += strings.Join(lines, "\n")
	}
	for name, s := range read {
		s = readRevision.ReplaceAllString(s, `"revision":0`)
		read[name] = normalizeRead(readCounters.ReplaceAllString(s, `"$1":"0"`))
	}
	return read, rt
}

// pushReads is what each audience reads: the players, and the table screen. The master is each scenario's positive control.
func (rt *rollsTable) pushReads(t *testing.T, offer string) map[string]string {
	t.Helper()
	text := func(m proto.Message) string {
		body, err := protojson.Marshal(m)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		return string(body) + "\n"
	}
	out := map[string]string{}
	for p, label := range map[*person]string{rt.caio: labelToren, rt.ana: labelPens} {
		e := rt.encounterOf(p)
		out[p.name] = text(&playv1.Encounter{HitRiders: e.GetHitRiders(), ReactionWindows: e.GetReactionWindows(), ReactionWait: e.GetReactionWait()}) +
			text(rt.logOf(p)) + text(rt.optionsOf(p, label)) + rt.refusalOf(t, p, offer) + "\n"
	}
	screen := must(rt.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: rt.campaign})))
	out["screen"] = text(screen.GetStage().GetCombat())
	return out
}

// enemyRace is the race of the master's enemy: the one that pushes, or a human.
func (rt *rollsTable) enemyRace(pushes bool) string {
	if !pushes {
		return "race:human"
	}
	return rt.featurePushEntry()
}

func (rt *rollsTable) hide(t *testing.T, label string) {
	t.Helper()
	must(rt.master.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[label], Hidden: true, IdempotencyKey: newKey(),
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
			if len(rt.featureOffersOf(rt.master)) != 1 {
				t.Fatal("the master reads no offer: the positive control")
			}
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

// A hidden creature that stops a push reads as a wall that stops it at the same square.
func TestAHiddenCreatureThatStopsAPushReadsAsAWall(t *testing.T) {
	push := func(t *testing.T, rt *rollsTable, offer string) {
		t.Helper()
		rt.answerPush(t, rt.caio, offer, playv1.HitRiderChoice_HIT_RIDER_CHOICE_PUSH)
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

// A push by an unseen enemy names it to no player.
func TestAPushByAnUnseenEnemyNamesItToNoPlayer(t *testing.T) {
	read, _ := pushTwin{npc: true, npcHidden: true, act: func(t *testing.T, rt *rollsTable, offer string) {
		t.Helper()
		rt.answerPush(t, rt.master, offer, playv1.HitRiderChoice_HIT_RIDER_CHOICE_PUSH)
		if !strings.Contains(rt.logOf(rt.master).String(), featurePushName) {
			t.Error("the master reads no name: the positive control")
		}
	}}.run(t)
	for name, s := range read {
		if strings.Contains(s, "Zorvak4321") {
			t.Errorf("%s reads the unseen enemy or its feature:\n%s", name, s)
		}
	}
}

// An offer that ended, or whose target was hidden, reads to the other player and the screen as a hit that offered nothing, and
// the attacker's player is told of it what is told of an offer that never was.
func TestAnEndedOfferReadsAsNoOffer(t *testing.T) {
	for name, act := range map[string]func(*testing.T, *rollsTable){
		"the undo of its hit":        func(t *testing.T, rt *rollsTable) { t.Helper(); rt.undoLast(t) },
		"the turn":                   func(t *testing.T, rt *rollsTable) { t.Helper(); rt.endTurn(rt.caio) },
		"the target hidden after it": func(t *testing.T, rt *rollsTable) { t.Helper(); rt.hide(t, "Esqueleto") },
	} {
		t.Run(name, func(t *testing.T) {
			step := func(t *testing.T, rt *rollsTable, _ string) { t.Helper(); act(t, rt) }
			var with, without map[string]string
			t.Run("with the offer", func(t *testing.T) {
				with, _ = pushTwin{toren: true, act: step}.run(t)
			})
			t.Run("without", func(t *testing.T) { without, _ = pushTwin{act: step}.run(t) })
			samePushReads(t, with, without, "Ana", "screen")
			// The attacker's player: the refusal is the last line before the events in both tables, and reads the same.
			if a, b := riderRefusal(with["Caio"]), riderRefusal(without["Caio"]); a != b {
				t.Errorf("Caio's refusals differ: %q and %q", a, b)
			}
		})
	}
}

// A target hidden before the damage opens no offer, and the attacker's player is refused as for one that does not exist.
func TestATargetHiddenAtTheHitOpensNoOffer(t *testing.T) {
	rt := newRollsTableWith(t, func(rt *rollsTable) { rt.featurePushRace() })
	rt.toTurn(labelToren)
	hit := rt.mustAttack(rt.caio, labelToren, dagger, "Esqueleto", []int32{19}, nil)
	rt.hide(t, "Esqueleto")
	rt.dice.ScriptFor(t, 4, 1)
	rt.damage(rt.master, hit.GetPendingDamage().GetId(), func(r *playv1.RollDamageRequest) {
		r.ExtrasChosen, r.Roll = true, &playv1.RollDamageRequest_RollInApp{RollInApp: true}
	})
	for _, p := range []*person{rt.master, rt.caio, rt.ana} {
		if got := rt.featureOffersOf(p); len(got) != 0 {
			t.Errorf("%s reads the offers %v", p.name, got)
		}
	}
	if a, b := rt.refusalOf(t, rt.caio, newKey()), rt.refusalOf(t, rt.caio, newKey()); a != b {
		t.Errorf("the refusals differ: %q and %q", a, b)
	}
}

// riderRefusal is the line of the refusal in what a player read.
func riderRefusal(read string) string {
	for _, line := range strings.Split(read, "\n") {
		if strings.HasPrefix(line, "failed_precondition") || strings.HasPrefix(line, "permission_denied") {
			return line
		}
	}
	return ""
}
