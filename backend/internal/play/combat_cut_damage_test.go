package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The lines of a cut damage start from the damage as rolled and the last cutter's ends on what landed, whatever changed it
// after the dice: Uncanny Dodge, a resistance, a vulnerability, half on a save. With two bards, the first reads rolled to
// rolled less its die and the last from there to what landed. What landed is the pending damage as it is kept: a player's
// character keeps its own resistance or vulnerability off it until the master applies the damage.

// cutDamage is one damage roll: the line of each cutter, in the order they answered, by the totals of one cut and of two.
type cutDamage struct {
	one, two []string
	// landed is what the target takes with one cut and with two.
	landed [2]int32
}

// play cuts the damage that waits, with a die of 2 and then a die of 1 (the second bard passes when two is false), lets after
// answer what comes later and checks every line.
func (c cutDamage) play(t *testing.T, tb *twoBards, bards [2]*user, pending string, two bool, after func()) {
	t.Helper()
	labels := []string{tb.cut(t, bards[0], typedAnswer(2))}
	want, landed := c.one, c.landed[0]
	if two {
		labels = append(labels, tb.cut(t, bards[1], typedAnswer(1)))
		want, landed = c.two, c.landed[1]
	} else {
		tb.cut(t, bards[1], passAnswer)
	}
	if after != nil {
		after()
	}
	if status, amount := tb.a.pendingOf(t, pending); amount != landed {
		t.Fatalf("the pending damage = %s for %d, want %d", status, amount, landed)
	}
	dice := []string{"d6 (2)", "d6 (1)"}
	for i, bard := range labels {
		tb.wantLine(t, "the master", tb.a.master, bard, bard+cutWords+dice[i]+" subtraído da jogada de dano de "+tb.roller+": "+want[i]+".")
		for who, u := range tb.others {
			tb.wantLine(t, who, u, bard, bard+cutWords+"o dano de "+tb.roller+" diminuiu.")
		}
	}
}

func bothCounts() map[string]bool { return map[string]bool{"one bard": false, "two bards": true} }

// The Goblin's typed 6 and +2 is 8 against Toren, cut by the players' bards: a rogue halves it after the dice. A raging
// barbarian's resistance is applied when the master applies the damage, after the roll and the dice, so the lines of a
// rage end on what the dice left.
func TestCutDamageLinesStartFromTheRollAndEndOnWhatLanded(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, class string
		level       int32
		rage        bool
		want        cutDamage
	}{
		{
			name: "Uncanny Dodge after the cut", class: "class:rogue", level: 5,
			want: cutDamage{one: []string{"8 → 3"}, two: []string{"8 → 6", "6 → 2"}, landed: [2]int32{3, 2}},
		},
		{
			name: "resistance of a rage", class: "class:barbarian", level: 2, rage: true,
			want: cutDamage{one: []string{"8 → 6"}, two: []string{"8 → 6", "6 → 5"}, landed: [2]int32{6, 5}},
		},
	} {
		for count, two := range bothCounts() {
			t.Run(tc.name+", "+count, func(t *testing.T) {
				t.Parallel()
				tb := playerBardsBesideA(t, tc.class, tc.level)
				if tc.rage {
					tb.a.execSQL(t, `INSERT INTO combatant_states (encounter_id, combatant_id, kind, started_round, created_at) SELECT encounter_id, id, 'rage', 1, now() FROM combatants WHERE label = 'Toren'`)
				}
				tb.a.mustAttack(t, tb.a.master, tb.e, "Goblin", sword, "Toren", d20(19))
				tb.cut(t, tb.a.ana, passAnswer)
				tb.cut(t, tb.a.bia, passAnswer)
				pending := tb.a.firstPending(t)
				tb.a.mustDamage(t, tb.a.master, tb.e, pending, typedDamage(6))
				var dodge func()
				if !tc.rage {
					dodge = func() { tb.dodge(t) }
				}
				tc.want.play(t, tb, [2]*user{tb.a.ana, tb.a.bia}, pending, two, dodge)
			})
		}
	}
}

// dodge has Toren's player use Uncanny Dodge.
func (tb *twoBards) dodge(t *testing.T) {
	t.Helper()
	w := tb.a.windowOf(t, tb.a.caio, playv1.ReactionKind_REACTION_KIND_UNCANNY_DODGE)
	if w == nil {
		t.Fatal("no Uncanny Dodge window")
	}
	tb.a.mustAnswer(t, tb.a.caio, tb.e, w.GetId(), useAnswer(0))
}

// playerBardsBesideA is playerBards with Toren of the class and level given.
func playerBardsBesideA(t *testing.T, class string, level int32) *twoBards {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", class, "race:human", level, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = bardFor(t, a, a.ana, "Reator")
		a.bri = bardFor(t, a, a.bia, "Brisa")
	})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3},
		players: map[string]int32{"Toren": 18, "Reator": 10, "Brisa": 1}, reveal: []string{"Goblin"},
		at: map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Reator": {4, 4}, "Brisa": {5, 4}},
	})
	e = a.passTo(t, e, "Goblin")
	return &twoBards{a: a, e: e, roller: "Goblin", others: a.goblinReaders()}
}

// damageBard is an enemy lore bard who is asked about damage rolls too.
func damageBard(t *testing.T, a *armed, name string) *charactersv1.Character {
	t.Helper()
	sheet := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
		BaseScores: abilities(10, 14, 12, 10, 16), RaceKey: "race:human", Classes: []*charactersv1.ClassLevel{classLevel("class:bard", 3, "subclass:lore")},
		WeaponKeys: []string{rapier}, CuttingWordsAsk: charactersv1.CuttingWordsAsk_CUTTING_WORDS_ASK_ALL,
	}}}
	res, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: name, Sheet: sheet,
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(%s) error = %v", name, err)
	}
	return res.Msg.GetCharacter()
}

// shrubTable is a theatre combat on the turn of the hero named, with two enemy bards and an Arbusto Desperto (resists
// piercing, vulnerable to fire), against Toren, Pensantus and Brisa. It returns the shrub's label.
func shrubTable(t *testing.T, turn string) (*twoBards, string) {
	t.Helper()
	var bardo, trova *charactersv1.Character
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.heroWith(t, a.campaignID, "Toren", classLevel("class:fighter", 2, ""), abilities(16, 12, 14, 10, 8), []string{rapier}, nil, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt},
			[]string{burningHands}, []string{burningHands})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, scores16(), []string{rapier}, nil)
		bardo, trova = damageBard(t, a, "Bardo"), damageBard(t, a, "Trova")
	})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: bardo.GetId()}, {CharacterId: trova.GetId()}}, npcRolls: []int{3, 2},
		players: map[string]int32{"Toren": 18, "Pensantus": 14, "Brisa": 10}, reveal: []string{"Bardo", "Trova"},
		setup: true, theatre: true,
	})
	a.h.roller.queue(1)
	res := a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Hidden = "monster:awakened-shrub", 1, new(false)
	})
	shrub := ""
	for _, c := range res.GetEncounter().GetCombatants() {
		if slices.Contains(res.GetCombatantIds(), c.GetId()) {
			shrub = c.GetLabel()
		}
	}
	e = a.passTo(t, a.begin(t, a.get(t, a.master)), turn)
	return &twoBards{a: a, e: e, roller: turn, others: readers{"Toren's player": a.caio, "Pensantus's player": a.ana, "Brisa's player": a.bia}}, shrub
}

// passAttackCuts has the master let the attack roll go for both bards.
func (tb *twoBards) passAttackCuts(t *testing.T) {
	t.Helper()
	tb.cut(t, tb.a.master, passAnswer)
	tb.cut(t, tb.a.master, passAnswer)
}

// Toren's rapier on the shrub: a typed 5 and +3 is 8, piercing, resisted.
func TestCutDamageLinesOfAResistedRoll(t *testing.T) {
	t.Parallel()
	for count, two := range bothCounts() {
		t.Run(count, func(t *testing.T) {
			t.Parallel()
			tb, shrub := shrubTable(t, "Toren")
			tb.a.mustAttack(t, tb.a.caio, tb.e, "Toren", rapier, shrub, d20(19))
			tb.passAttackCuts(t)
			pending := tb.a.firstPending(t)
			tb.a.mustDamage(t, tb.a.caio, tb.e, pending, typedDamage(5))
			want := cutDamage{one: []string{"8 → 3"}, two: []string{"8 → 6", "6 → 2"}, landed: [2]int32{3, 2}}
			want.play(t, tb, [2]*user{tb.a.master, tb.a.master}, pending, two, nil)
		})
	}
}

// Pensantus's Fire Bolt on the shrub: a typed 6 of fire, doubled.
func TestCutDamageLinesOfAVulnerableTarget(t *testing.T) {
	t.Parallel()
	for count, two := range bothCounts() {
		t.Run(count, func(t *testing.T) {
			t.Parallel()
			tb, shrub := shrubTable(t, "Pensantus")
			tb.a.mustAttack(t, tb.a.ana, tb.e, "Pensantus", fireBolt, shrub, d20(19))
			tb.passAttackCuts(t)
			pending := tb.a.firstPending(t)
			tb.a.mustDamage(t, tb.a.ana, tb.e, pending, typedDamage(6))
			want := cutDamage{one: []string{"6 → 8"}, two: []string{"6 → 4", "4 → 6"}, landed: [2]int32{8, 6}}
			want.play(t, tb, [2]*user{tb.a.master, tb.a.master}, pending, two, nil)
		})
	}
}

// Burning Hands on Trova, who passes the save: a typed 10, halved.
func TestCutDamageLinesOfAPassedSave(t *testing.T) {
	t.Parallel()
	for count, two := range bothCounts() {
		t.Run(count, func(t *testing.T) {
			t.Parallel()
			tb, _ := shrubTable(t, "Pensantus")
			tb.a.h.roller.queue(20)
			if _, err := tb.a.cast(t, tb.a.ana, tb.e, "Pensantus", burningHands, slotOfLevel(1), tb.a.at(t, "Trova"), noCastRoll); err != nil {
				t.Fatalf("CastSpell() error = %v", err)
			}
			pending := tb.a.firstPending(t)
			tb.a.mustDamage(t, tb.a.ana, tb.e, pending, typedDamage(10))
			want := cutDamage{one: []string{"10 → 4"}, two: []string{"10 → 8", "8 → 3"}, landed: [2]int32{4, 3}}
			want.play(t, tb, [2]*user{tb.a.master, tb.a.master}, pending, two, nil)
		})
	}
}
