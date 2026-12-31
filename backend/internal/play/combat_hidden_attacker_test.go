package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The attack of a creature the master hid, in the game (RN-34): every road of an attack proposes advantage, and the
// master takes the mode without the mark with no reason. These tests need the database (MEURPG_TEST_DATABASE_URL).

const hiddenGoblin = "Goblin 2"

// goblinBeside is a goblin east of Toren.
func goblinBeside() beast { return beast{hiddenGoblin, "monster:goblin", 7, 7} }

// ambush hides the creatures and passes to the first one.
func (c *cave) ambush(t *testing.T, e *playv1.Encounter, hidden ...string) *playv1.Encounter {
	t.Helper()
	for _, label := range hidden {
		c.setHidden(t, e, label)
	}
	return c.passTo(t, e, hidden[0])
}

// attackKeys are the melee attack and the bow of a goblin, as the master reads its options.
func attackKeys(t *testing.T, o *playv1.GetTurnOptionsResponse) (melee, bow string) {
	t.Helper()
	for _, a := range o.GetOptions().GetAttacks() {
		if a.GetAttack().GetMelee() {
			melee = a.GetAttack().GetKey()
		} else {
			bow = a.GetAttack().GetKey()
		}
	}
	if melee == "" || bow == "" {
		t.Fatalf("attacks = %v, want a melee one and a bow", o.GetOptions().GetAttacks())
	}
	return melee, bow
}

// wantHiddenRoll checks a proposal: the mode, the mode without the mark, and how many reasons are of the master's mark.
func wantHiddenRoll(t *testing.T, what string, mode, without playv1.RollMode, sources []*playv1.AdvantageSource, wantMode, wantWithout playv1.RollMode, marks int) {
	t.Helper()
	got := 0
	for _, s := range sources {
		if s.GetKind() == hiddenKind {
			got++
		}
	}
	if mode != wantMode || without != wantWithout || got != marks {
		t.Errorf("%s: mode %v, without %v, sources %v; want %v, %v and %d of the mark", what, mode, without, sources, wantMode, wantWithout, marks)
	}
}

// twoDice types the pair of a roll with advantage, both with the face.
func twoDice(face int32) func(*playv1.RollAttackRequest) {
	return func(r *playv1.RollAttackRequest) { r.D20Faces = []int32{face, face} }
}

// rolledOnHidden types the d20 of an NPC's attack on a player's character: the pair when the NPC is hidden.
func rolledOnHidden(hidden bool, face int32) func(*playv1.RollAttackRequest) {
	if hidden {
		return twoDice(face)
	}
	return d20(face)
}

// askedWith types the d20 of a roll with the mode: one face, or the face twice.
func askedWith(mode playv1.RollMode, face int32, dice int) func(*playv1.RollAttackRequest) {
	return func(r *playv1.RollAttackRequest) {
		d20(face)(r)
		if dice == 2 {
			r.Roll, r.D20Faces = nil, []int32{face, face}
		}
		r.RollMode = mode
	}
}

// On a map and without one, at each distance: advantage, one reason, and the sentence. The roll takes it, and after the
// reveal it is as before.
func TestAnAttackOfAHiddenCreatureProposesAdvantage(t *testing.T) {
	t.Parallel()
	for name, theatre := range map[string]bool{"on a map": false, "without a map": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCave(t)
			e := c.ambush(t, c.bestiaryFight(t, theatre, goblinBeside()), hiddenGoblin)
			opts := c.mustOptions(t, c.master, e, hiddenGoblin)
			melee, bow := attackKeys(t, opts)
			tg := targetOf(opts, melee, "Toren")
			wantHiddenRoll(t, "melee", tg.GetRollMode(), tg.GetModeWithoutMark(), tg.GetSources(), askAdv, askNormal, 1)
			if len(tg.GetSources()) != 1 || tg.GetSources()[0].GetTextPt() != "Toren não vê o Goblin 2, que você escondeu" {
				t.Errorf("sources = %v, want the one reason", tg.GetSources())
			}
			if theatre {
				wantHiddenAtEachDistance(t, targetOf(opts, bow, "Toren"))
			}
			roll := c.mustAttack(t, c.master, e, hiddenGoblin, melee, "Toren", inAppRoll).GetRoll()
			if roll.GetMode() != askAdv || len(roll.GetD20().GetFaces()) != 2 || len(roll.GetSources()) != 1 || roll.GetSources()[0].GetKind() != hiddenKind {
				t.Errorf("RollAttack = %v, want advantage over two d20 for the mark", roll)
			}

			showNPC(t, c.armed, e, hiddenGoblin)
			tg = targetOf(c.mustOptions(t, c.master, e, hiddenGoblin), melee, "Toren")
			wantHiddenRoll(t, "after the reveal", tg.GetRollMode(), tg.GetModeWithoutMark(), tg.GetSources(), askNormal, askNothing, 0)
		})
	}
}

// wantHiddenAtEachDistance checks each distance of the goblin's bow. Beside Toren, who does not see it, the shot has no
// disadvantage for him; past the normal range the range's own disadvantage cancels the mark.
func wantHiddenAtEachDistance(t *testing.T, shot *playv1.TargetInReach) {
	t.Helper()
	long := playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_LONG_RANGE
	want := map[playv1.AttackDistance]struct {
		mode, without playv1.RollMode
		kinds         []playv1.AdvantageSourceKind
	}{
		playv1.AttackDistance_ATTACK_DISTANCE_BESIDE:   {askAdv, askDisadv, []playv1.AdvantageSourceKind{hiddenKind}},
		playv1.AttackDistance_ATTACK_DISTANCE_IN_REACH: {askAdv, askNormal, []playv1.AdvantageSourceKind{hiddenKind}},
		playv1.AttackDistance_ATTACK_DISTANCE_LONG:     {askNormal, askDisadv, []playv1.AdvantageSourceKind{hiddenKind, long}},
		playv1.AttackDistance_ATTACK_DISTANCE_BEYOND:   {askNormal, askDisadv, []playv1.AdvantageSourceKind{hiddenKind, long}},
	}
	if len(shot.GetAtDistance()) != len(want) {
		t.Fatalf("the bow lists %v, want the %d distances", shot.GetAtDistance(), len(want))
	}
	for _, at := range shot.GetAtDistance() {
		var kinds []playv1.AdvantageSourceKind
		for _, src := range at.GetSources() {
			kinds = append(kinds, src.GetKind())
		}
		slices.Sort(kinds)
		w := want[at.GetDistance()]
		slices.Sort(w.kinds)
		if at.GetRollMode() != w.mode || at.GetModeWithoutMark() != w.without || !slices.Equal(kinds, w.kinds) {
			t.Errorf("at %v: %v, want %v, %v without the mark and the sources %v", at.GetDistance(), at, w.mode, w.without, w.kinds)
		}
	}
}

// The mode without the mark needs no reason: "Normal", or "Desvantagem" against a Dodging target, which the dodge does
// not hold against the mark. With a prone target the mark changes nothing, and "Normal" needs a reason as before.
func TestTheModeWithoutTheMarkNeedsNoReason(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		prone, dodge    bool
		without, choose playv1.RollMode
		dice            int
	}{
		"normal":         {without: askNormal, choose: askNormal, dice: 1},
		"a dodge":        {dodge: true, without: askDisadv, choose: askDisadv, dice: 2},
		"a prone target": {prone: true, without: askNothing, choose: askNormal, dice: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCave(t)
			e := c.ambush(t, c.bestiaryFight(t, false, goblinBeside()), hiddenGoblin)
			c.defend(t, e, tc.prone, tc.dodge)
			opts := c.mustOptions(t, c.master, e, hiddenGoblin)
			melee, _ := attackKeys(t, opts)
			tg := targetOf(opts, melee, "Toren")
			wantHiddenRoll(t, "options", tg.GetRollMode(), tg.GetModeWithoutMark(), tg.GetSources(), askAdv, tc.without, 1)
			res, err := c.attack(t, c.master, e, hiddenGoblin, melee, "Toren", askedWith(tc.choose, 10, tc.dice))
			if tc.prone {
				wantCode(t, "normal with the target prone and no reason", err, connect.CodeInvalidArgument)
				return
			}
			if err != nil {
				t.Fatalf("RollAttack(%v, no reason) error = %v", tc.choose, err)
			}
			if got := res.GetRoll().GetMode(); got != tc.choose {
				t.Errorf("mode = %v, want %v", got, tc.choose)
			}
		})
	}
}

// defend puts Toren prone, or Dodging.
func (c *cave) defend(t *testing.T, e *playv1.Encounter, prone, dodge bool) {
	t.Helper()
	if prone {
		c.setConditions(t, e, "Toren", "condition:prone")
	}
	if dodge {
		c.dodge(t, e, "Toren")
	}
}

// A hide, a fog that hides the creature and its invisibility keep their own source; a lit creature on a fog map has the
// mark's.
func TestAHiddenCreatureUnseenAnotherWayHasOneSource(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		fog, dark, invisible bool
		kind                 playv1.AdvantageSourceKind
		without              playv1.RollMode
	}{
		"fog, lit":  {fog: true, kind: hiddenKind, without: askNormal},
		"fog, dark": {fog: true, dark: true, kind: playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_UNSEEN_ATTACKER},
		"invisible": {invisible: true, kind: playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_INVISIBLE_ATTACKER},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCave(t)
			switch {
			case tc.dark:
				c = darkCave(t, c).cave
			case tc.fog:
				c = newFogCaveWith(t, c).cave
			}
			e := c.ambush(t, c.bestiaryFight(t, false, goblinBeside()), hiddenGoblin)
			if tc.invisible {
				c.setConditions(t, e, hiddenGoblin, veilCondition)
			}
			opts := c.mustOptions(t, c.master, e, hiddenGoblin)
			melee, _ := attackKeys(t, opts)
			tg := targetOf(opts, melee, "Toren")
			wantProposal(t, tg, askAdv, tc.without, tc.kind)
		})
	}
	t.Run("hiding", func(t *testing.T) {
		t.Parallel()
		c := newSneaks(t).arena(t, arenaPlan{})
		c.advance(t, c.hob)
		c.mustResolveHide(t, c.mustHide(t, c.master, c.hob, "", 20).GetId(), nil)
		c.setHidden(t, c.hob, true)
		c.advance(t, "Toren")
		e := c.advance(t, c.hob)
		tg := c.firstAttackTarget(t, e, c.hob, "Toren")
		wantProposal(t, tg, askAdv, askNothing, playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_UNSEEN_ATTACKER)
	})
}

// firstAttackTarget is the label as a target of the creature's first attack.
func (c *cx) firstAttackTarget(t *testing.T, e *playv1.Encounter, attacker, label string) *playv1.TargetInReach {
	t.Helper()
	opts := c.mustOptions(t, c.master, e, attacker)
	return targetOf(opts, opts.GetAttackTargets()[0].GetAttackKey(), label)
}

// A monster attacked by a hidden monster is as before. A hidden shooter beside Toren, who does not see it, has no
// disadvantage for him, and the mode as if seen is taken with no reason.
func TestAHiddenShooterBesideAnEnemyInTheGame(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	e := c.ambush(t, c.bestiaryFight(t, false, goblinBeside(), beast{"Goblin 1", "monster:goblin", 18, 5}), hiddenGoblin)
	opts := c.mustOptions(t, c.master, e, hiddenGoblin)
	melee, bow := attackKeys(t, opts)
	tg := targetOf(opts, melee, "Goblin 1")
	wantHiddenRoll(t, "monster", tg.GetRollMode(), tg.GetModeWithoutMark(), tg.GetSources(), askNormal, askNothing, 0)
	tg = targetOf(opts, bow, "Brisa")
	wantHiddenRoll(t, "shot at Brisa", tg.GetRollMode(), tg.GetModeWithoutMark(), tg.GetSources(), askAdv, askDisadv, 1)
	res := c.mustAttack(t, c.master, e, hiddenGoblin, bow, "Brisa", func(r *playv1.RollAttackRequest) {
		r.RollMode, r.D20Faces = askDisadv, []int32{10, 12}
	})
	if got := res.GetRoll().GetMode(); got != askDisadv {
		t.Errorf("mode = %v, want disadvantage with no reason", got)
	}
}

// A spell attack proposes the advantage too, and takes "Normal" with no reason: a leveled spell through CastSpell, a
// cantrip through RollAttack.
func TestASpellAttackOfAHiddenCreature(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ ask, want playv1.RollMode }{
		"as proposed": {askNothing, askAdv},
		"normal":      {askNormal, askNormal},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCave(t)
			priest := c.enemy(t, "Clérigo", &charactersv1.FullSheet{
				BaseScores: abilities(10, 14, 12, 10, 16), RaceKey: "race:human",
				Classes: []*charactersv1.ClassLevel{{ClassKey: "class:cleric", Level: 3}}, PreparedSpellKeys: []string{guidingBolt},
			})
			e := c.ambush(t, c.enemyFight(t, priest, 10), "Clérigo")
			res := c.mustCast(t, c.master, e, "Clérigo", guidingBolt, slotOfLevel(1), c.at(t, "Toren"), func(r *playv1.CastSpellRequest) {
				spellRollInApp(r)
				r.RollMode = tc.ask
			})
			target := res.GetCast().GetTargets()[0]
			wantHiddenRoll(t, "cast", target.GetAttackMode(), askNothing, target.GetAttackSources(), tc.want, askNothing, 1)
		})
		t.Run("cantrip "+name, func(t *testing.T) {
			t.Parallel()
			c := newCave(t)
			mage := c.enemy(t, "Mago", &charactersv1.FullSheet{
				BaseScores: abilities(10, 14, 12, 16, 10), RaceKey: "race:human",
				Classes: []*charactersv1.ClassLevel{{ClassKey: "class:wizard", Level: 3}}, CantripKeys: []string{fireBolt},
			})
			e := c.ambush(t, c.enemyFight(t, mage, 10), "Mago")
			roll := c.mustAttack(t, c.master, e, "Mago", fireBolt, "Toren", func(r *playv1.RollAttackRequest) {
				inAppRoll(r)
				r.RollMode = tc.ask
			}).GetRoll()
			wantHiddenRoll(t, "cantrip", roll.GetMode(), askNothing, roll.GetSources(), tc.want, askNothing, 1)
		})
	}
}

// enemy creates an NPC with a full sheet.
func (c *cave) enemy(t *testing.T, name string, sheet *charactersv1.FullSheet) *charactersv1.Character {
	t.Helper()
	res, err := c.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: c.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: name,
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: sheet}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(%s) error = %v", name, err)
	}
	return res.Msg.GetCharacter()
}

// enemyFight is bestiaryFight with one NPC of its own sheet east of Toren, who is at column 6: at 7 it is beside him.
func (c *cave) enemyFight(t *testing.T, npc *charactersv1.Character, col int32) *playv1.Encounter {
	t.Helper()
	return c.start(t, plan{
		players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		npcs:    []*playv1.Participant{{CharacterId: npc.GetId()}}, npcRolls: []int{2}, reveal: []string{npc.GetName()},
		at: map[string][2]int32{"Toren": {6, 7}, "Pensantus": {5, 8}, "Brisa": {4, 7}, npc.GetName(): {col, 7}},
	})
}

// A held roll (a halfling's 1) takes "Normal" with no reason, when it is held and when it is answered.
func TestAHeldRollOfAHiddenCreatureTakesNormalWithNoReason(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	thief := c.enemy(t, "Ladino", &charactersv1.FullSheet{
		BaseScores: &rulesv1.AbilityScores{Strength: 14, Dexterity: 14, Constitution: 12, Intelligence: 10, Wisdom: 10, Charisma: 8}, RaceKey: "race:halfling",
		Classes: []*charactersv1.ClassLevel{{ClassKey: "class:fighter", Level: 2}}, WeaponKeys: []string{rapier},
	})
	e := c.ambush(t, c.enemyFight(t, thief, 7), "Ladino")
	held := c.mustAttack(t, c.master, e, "Ladino", rapier, "Toren", askedWith(askNormal, 1, 1))
	if held.GetHeldRollOffer().GetLucky() == nil {
		t.Fatalf("the roll = %v, want the Lucky question", held)
	}
	answer, err := c.answerLucky(t, c.master, e, held.GetHeldRollOffer().GetHoldId(), rerollTyped(12))
	if err != nil {
		t.Fatalf("AnswerLucky() error = %v", err)
	}
	if roll := answer.GetAttack().GetRoll(); roll.GetMode() != askNormal || len(roll.GetD20().GetFaces()) != 1 {
		t.Errorf("the settled roll = %v, want normal over one d20", roll)
	}
}

// The opportunity attack of a hidden creature proposes advantage and takes "Normal" with no reason.
func TestAnOpportunityAttackOfAHiddenCreature(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	e := c.bestiaryFight(t, false, goblinBeside())
	c.setHidden(t, e, hiddenGoblin)
	c.walkAway(t)
	offers := c.offersOf(t, c.master)
	if len(offers) != 1 || len(offers[0].GetAttacks()) == 0 {
		t.Fatalf("offers = %v, want the goblin's", offers)
	}
	atk := offers[0].GetAttacks()[0]
	wantHiddenRoll(t, "offer", atk.GetRollMode(), askNothing, atk.GetSources(), askAdv, askNothing, 1)
	res := c.mustAttack(t, c.master, e, hiddenGoblin, atk.GetKey(), "Toren", func(r *playv1.RollAttackRequest) {
		askedWith(askNormal, 10, 1)(r)
		r.OpportunityOfferId = offers[0].GetId()
	})
	if got := res.GetRoll().GetMode(); got != askNormal {
		t.Errorf("mode = %v, want normal with no reason", got)
	}
}

// A legendary attack and a second attack of the same turn have the mark's advantage too.
func TestTheLegendaryAndTheSecondAttackOfAHiddenCreature(t *testing.T) {
	t.Parallel()
	t.Run("legendary", func(t *testing.T) {
		t.Parallel()
		a, e := onToren(t)
		a.setHidden(t, e, "Draco")
		roll := a.mustAttack(t, a.master, e, "Draco", dragonTail, "Toren", func(r *playv1.RollAttackRequest) {
			inAppRoll(r)
			r.LegendaryOption = "tail-attack"
		}).GetRoll()
		wantHiddenRoll(t, "tail", roll.GetMode(), askNothing, roll.GetSources(), askAdv, askNothing, 1)
	})
	t.Run("second attack", func(t *testing.T) {
		t.Parallel()
		c := newCave(t)
		e := c.ambush(t, c.bestiaryFight(t, true, beast{label: "Urso", key: "monster:brown-bear"}), "Urso")
		lists := c.mustOptions(t, c.master, e, "Urso").GetAttackTargets()
		if len(lists) < 2 {
			t.Fatalf("the bear's attacks = %v, want two", lists)
		}
		for _, list := range lists[:2] {
			roll := c.mustAttack(t, c.master, e, "Urso", list.GetAttackKey(), "Toren", inAppRoll).GetRoll()
			wantHiddenRoll(t, list.GetAttackKey(), roll.GetMode(), askNothing, roll.GetSources(), askAdv, askNothing, 1)
		}
	})
}

// The mark is for NPCs alone: a player's creature is never hidden, as their character is not.
func TestTheMasterCannotHideAPlayersCreature(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	a.mustCastSummon(t, a.ana, a.pens, findFamiliar, nil, 0, []string{"monster:owl"}, "Nanquim")
	e := a.familiarFight(t, map[string]int32{"Toren": 18, "Pensantus": 10, "Sálvia": 1, "Nanquim": 2})
	_, err := a.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Nanquim"), IdempotencyKey: newKey(), Hidden: true,
	}))
	wantCode(t, "hiding a familiar", err, connect.CodeInvalidArgument)
}
