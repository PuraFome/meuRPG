package play

import (
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The second creature of a weapon cantrip (#868) on the attack's line, under the undo, hidden, typed and held. The line and
// the hidden creature are read from the log of each reader.

func secondWizard() weaponHero {
	h := plainWizard(5)
	h.second = true
	return h
}

// attackLineOf is the reader's one attack line.
func (a *armed) attackLineOf(t *testing.T, u *user, e *playv1.Encounter) *playv1.CombatLogEntry {
	t.Helper()
	lines := a.readiedLines(t, u, e, playv1.CombatLogKind_COMBAT_LOG_KIND_ATTACK)
	if len(lines) != 1 {
		t.Fatalf("attack lines = %v, want one", lines)
	}
	return lines[0]
}

// npcSheet is an enemy with a full sheet.
func (a *armed) npcSheet(t *testing.T, name string, sheet *charactersv1.FullSheet) string {
	t.Helper()
	res, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: name,
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: sheet}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(%s) error = %v", name, err)
	}
	return res.Msg.GetCharacter().GetId()
}

// Every reader has the second creature on the attack's line, with the damage as it stands; the dice are the master's and
// the attacker's player's.
func TestTheSecondCreatureIsOnTheAttacksLineForEachReader(t *testing.T) {
	t.Parallel()
	a, e, p := secondFight(t)
	a.h.roller.queue(3, 5)
	res := a.mustDamage(t, a.caio, e, p.GetId(), second(a.id(t, "Pensantus")))
	other := res.GetCastPendingDamages()[0]
	for name, u := range map[string]*user{"the master": a.master, "the attacker's player": a.caio, "the second's player": a.ana, "another player": a.bia} {
		two := a.attackLineOf(t, u, e).GetSecondCreature()
		if two.GetTargetId() != a.id(t, "Pensantus") || two.GetTargetLabel() != "Pensantus" || two.GetDamage().GetAmount() != 8 || two.GetDamage().GetStatus() != playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_ROLLED {
			t.Errorf("%s reads the second creature %v, want Pensantus, 8, waiting", name, two)
		}
		if got := two.GetDamage().GetRoll() != nil; got != (u == a.master || u == a.caio) {
			t.Errorf("%s reads the second dice %v", name, got)
		}
	}
	mustNotContain(t, "the table screen", asJSON(t, a.mustGetScreen(t)), "Brasa", emberKey)
	hitDamage := a.attackLineOf(t, a.ana, e).GetDamage()
	if _, err := a.settle(t, a.master, e, other.GetId(), true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	line := a.attackLineOf(t, a.ana, e)
	if got := line.GetSecondCreature().GetDamage(); got.GetStatus() != playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_APPLIED {
		t.Errorf("after the apply the line's second damage = %v, want applied", got)
	}
	if !proto.Equal(line.GetDamage(), hitDamage) {
		t.Errorf("the apply of the second damage moved the hit's: %v, was %v", line.GetDamage(), hitDamage)
	}
}

// An NPC's cantrip, the second creature hidden: the master reads it on the line; the players read the line of an attack with
// no second creature, then and after the creature is shown.
func TestAHiddenSecondCreatureIsOnTheMastersLineAlone(t *testing.T) {
	t.Parallel()
	a := weaponCantripParty(t, secondWizard())
	vulto := a.npcSheet(t, "Vulto", &charactersv1.FullSheet{
		BaseScores: &rulesv1.AbilityScores{Strength: 14, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8},
		RaceKey:    "race:human", Classes: []*charactersv1.ClassLevel{{ClassKey: "class:wizard", Level: 5}},
		WeaponKeys: []string{"equipment:dagger"}, CantripKeys: []string{emberKey},
	})
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}, {CharacterId: vulto}},
		npcRolls: []int{3, 20},
		players:  map[string]int32{"Toren": 5, "Pensantus": 4, "Brisa": 1},
		reveal:   []string{"Vulto"},
		at:       map[string][2]int32{"Vulto": {3, 3}, "Pensantus": {4, 3}, "Goblin": {5, 3}, "Toren": {10, 3}, "Brisa": {8, 8}},
	})
	hit := a.mustAttack(t, a.master, e, "Vulto", emberDagger, "Pensantus", d20(19))
	a.h.roller.queue(3, 4, 5)
	a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), second(a.id(t, "Goblin")))
	if got := a.attackLineOf(t, a.master, e).GetSecondCreature().GetTargetLabel(); got != "Goblin" {
		t.Errorf("the master reads the second creature %q, want the hidden Goblin", got)
	}
	check := func(when string) {
		t.Helper()
		for name, u := range map[string]*user{"the target's player": a.ana, "another player": a.caio} {
			line := a.attackLineOf(t, u, e)
			if line.GetSecondCreature() != nil || line.GetTargetLabel() != "Pensantus" {
				t.Errorf("%s: %s reads %v, want the attack with no second creature", when, name, line)
			}
		}
	}
	check("hidden")
	showNPC(t, a, e, "Goblin")
	check("shown later")
}

// With physical dice the second damage is one more typed part, "second": asked with a second creature and only then, within
// the range of its dice.
func TestTheTypedSecondSum(t *testing.T) {
	t.Parallel()
	a, e := weaponDuel(t, secondWizard(), 1)
	a.moveTo(t, e, "Pensantus", 4, 4)
	p := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15)).GetPendingDamage()
	with := func(secondID string, sum ...int32) func(*playv1.RollDamageRequest) {
		parts := []*playv1.TypedPart{{PartKey: partWeapon, Sum: 2}, {PartKey: emberKey, Sum: 4}}
		for _, s := range sum {
			parts = append(parts, &playv1.TypedPart{PartKey: "second", Sum: s})
		}
		return func(r *playv1.RollDamageRequest) { typedParts(parts...)(r); r.SecondTargetId = secondID }
	}
	pens := a.id(t, "Pensantus")
	for name, set := range map[string]func(*playv1.RollDamageRequest){"missing": with(pens), "over the range": with(pens, 9), "extra": with("", 5)} {
		if _, err := a.damage(t, a.caio, e, p.GetId(), set); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: error = %v, want invalid_argument", name, err)
		}
	}
	res := a.mustDamage(t, a.caio, e, p.GetId(), with(pens, 5))
	if got := res.GetCastPendingDamages(); len(got) != 1 || got[0].GetAmount() != 8 {
		t.Errorf("the second damage = %v, want 5 + 3", got)
	}
}

// A damage roll held by Cutting Words keeps the second creature picked and its dice, which the die does not cut: dice
// rolled in the app, a typed sum (no faces) and the modifier alone (no dice, below level 5) are all run again.
func TestAHeldDamageRollKeepsTheSecondCreature(t *testing.T) {
	t.Parallel()
	typedSecond := func(id string) func(*playv1.RollDamageRequest) {
		return func(r *playv1.RollDamageRequest) {
			typedParts(&playv1.TypedPart{PartKey: partWeapon, Sum: 2}, &playv1.TypedPart{PartKey: emberKey, Sum: 4}, &playv1.TypedPart{PartKey: "second", Sum: 5})(r)
			r.SecondTargetId = id
		}
	}
	for name, c := range map[string]struct {
		level  int32
		roll   func(string) func(*playv1.RollDamageRequest)
		faces  []int
		amount int32
	}{
		"in the app":         {level: 5, roll: second, faces: []int{3, 4, 5}, amount: 8},
		"a typed sum":        {level: 5, roll: typedSecond, amount: 8},
		"the modifier alone": {level: 1, roll: second, faces: []int{3}, amount: 3},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			heldSecondDamage(t, c.level, c.roll, c.faces, c.amount)
		})
	}
}

func heldSecondDamage(t *testing.T, level int32, roll func(string) func(*playv1.RollDamageRequest), faces []int, amount int32) {
	t.Helper()
	h := plainWizard(level)
	h.second = true
	a := weaponCantripParty(t, h)
	bard := a.npcSheet(t, "Trovador", &charactersv1.FullSheet{
		BaseScores: abilities(10, 14, 12, 10, 16), RaceKey: "race:human",
		Classes:    []*charactersv1.ClassLevel{classLevel("class:bard", 3, "subclass:lore")},
		WeaponKeys: []string{rapier}, CuttingWordsAsk: charactersv1.CuttingWordsAsk_CUTTING_WORDS_ASK_ALL,
	})
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}, {CharacterId: bard}},
		npcRolls: []int{3, 2},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		reveal:   []string{"Goblin", "Trovador"},
		at:       map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {4, 4}, "Trovador": {6, 3}, "Brisa": {8, 8}},
	})
	hit := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(19))
	a.mustAnswer(t, a.master, e, a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS).GetId(), passAnswer)
	pend := hit.GetPendingDamage().GetId()
	if pend == "" {
		pend = a.firstPending(t)
	}
	a.h.roller.queue(faces...)
	a.mustDamage(t, a.caio, e, pend, roll(a.id(t, "Pensantus")))
	w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS)
	if w == nil {
		t.Fatal("the bard has no window on the damage roll")
	}
	a.mustAnswer(t, a.master, e, w.GetId(), typedAnswer(2))
	two := a.attackLineOf(t, a.caio, e).GetSecondCreature()
	if two.GetTargetLabel() != "Pensantus" || two.GetDamage().GetAmount() != amount {
		t.Errorf("after the reaction the second creature = %v, want Pensantus and %d", two, amount)
	}
}

// The second damage that ends a concentration: the undo of its apply gives the concentration back, and the undo of the roll
// takes the damage away.
func TestUndoOfASecondDamageThatEndedAConcentration(t *testing.T) {
	t.Parallel()
	a := weaponCantripParty(t, secondWizard())
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3},
		players: map[string]int32{"Pensantus": 20, "Toren": 18, "Brisa": 1},
		reveal:  []string{"Goblin"},
		at:      map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {4, 4}, "Brisa": {8, 8}},
	})
	one := int32(1)
	if _, err := a.master.play.AdjustCharacterVitals(t.Context(), connect.NewRequest(&playv1.AdjustCharacterVitalsRequest{
		CampaignId: a.campaignID, CharacterId: a.pens.GetId(), IdempotencyKey: newKey(), ExpectedRevision: a.master.revisionOf(t, a.campaignID, a.pens.GetId()), HitPointsCurrent: &one,
	})); err != nil {
		t.Fatalf("AdjustCharacterVitals() error = %v", err)
	}
	a.mustReady(t, a.ana, a.readySpell(t, e, "Pensantus", fireBolt, 0, ""))
	e = a.passTo(t, e, "Toren")
	hit := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15))
	a.h.roller.queue(3, 4, 5)
	res := a.mustDamage(t, a.caio, e, hit.GetPendingDamage().GetId(), second(a.id(t, "Pensantus")))
	concentration := func() string { return byLabel(t, a.get(t, a.master), "Pensantus").GetConcentrationSpell() }
	if _, err := a.settle(t, a.master, e, res.GetCastPendingDamages()[0].GetId(), true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	if got := concentration(); got != "" {
		t.Fatalf("at 0 hit points the concentration = %q, want it ended", got)
	}
	a.undoLast(t, e)
	if got := concentration(); got != fireBolt {
		t.Errorf("after the undo of the apply the concentration = %q, want %q", got, fireBolt)
	}
	a.undoLast(t, e)
	if got := a.mustOptions(t, a.caio, e, "Toren").GetPendingDamages(); len(got) != 1 || got[0].GetRoll() != nil {
		t.Errorf("after the undo of the roll: %v, want the hit's alone, to roll", got)
	}
}

// After an extra is taken out of the hit's damage, the second damage stands and no second creature is picked again. The
// take-out ends the undo chain; the sum of the new roll carries the second damage, so its undo takes both back.
func TestTheSecondDamageGoesWithTheSumRolledAfterATakeOut(t *testing.T) {
	t.Parallel()
	rogue := weaponHero{classes: []*charactersv1.ClassLevel{{ClassKey: "class:rogue", Level: 4}, {ClassKey: "class:wizard", Level: 1}}, weapons: []string{"equipment:dagger"}, second: true}
	a, e := weaponDuel(t, rogue, 1)
	a.moveTo(t, e, "Pensantus", 3, 4)
	a.moveTo(t, e, "Brisa", 3, 5) // beside Pensantus, for the Sneak Attack
	before, _, _ := a.hp(t, "Goblin")
	hit := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Pensantus", d20(15))
	id, goblin := hit.GetPendingDamage().GetId(), a.id(t, "Goblin")
	res := a.mustDamage(t, a.caio, e, id, func(r *playv1.RollDamageRequest) {
		extrasMarked([]*playv1.SelectedExtra{{Key: "sneak-attack"}},
			&playv1.TypedPart{DamageType: groupPiercing, Sum: 5}, &playv1.TypedPart{PartKey: emberKey, Sum: 1}, &playv1.TypedPart{PartKey: "second", Sum: 1})(r)
		r.SecondTargetId = goblin
	})
	two := res.GetCastPendingDamages()[0].GetId()
	hurt, _, _ := a.hp(t, "Goblin")
	if _, err := a.master.combat.RemoveDamagePart(t.Context(), connect.NewRequest(&playv1.RemoveDamagePartRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), PendingDamageId: id, PartKey: "sneak-attack", Reason: "não vale", IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveDamagePart() error = %v", err)
	}
	line := func() string {
		return a.attackLineOf(t, a.master, e).GetSecondCreature().GetTargetLabel()
	}
	if got, _, _ := a.hp(t, "Goblin"); got != hurt || line() != "Goblin" {
		t.Errorf("after the take-out: Goblin %d hit points (was %d), line %q; want the second damage standing", got, hurt, line())
	}
	if _, err := a.damage(t, a.caio, e, id, second(goblin)); connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("a second creature on the awaited sum: error = %v, want not found", err)
	}
	a.h.roller.queue(2)
	a.mustDamage(t, a.caio, e, id, inAppDamage)
	if got, _, _ := a.hp(t, "Goblin"); got != hurt || line() != "Goblin" {
		t.Errorf("after the sum: Goblin %d hit points (was %d), line %q; want the second damage standing", got, hurt, line())
	}
	a.undoLast(t, e)
	var rows int
	if err := a.h.pool.QueryRow(t.Context(), `SELECT count(*) FROM pending_damages WHERE id = $1`, two).Scan(&rows); err != nil {
		t.Fatalf("count the second damage: %v", err)
	}
	if got, _, _ := a.hp(t, "Goblin"); rows != 0 || got != before || line() != "" {
		t.Errorf("after the undo of the sum: %d rows, Goblin %d hit points (was %d), line %q; want none of the second damage", rows, got, before, line())
	}
}

// The table's minimum of a damage die of a type (#757) counts the second creature's die too: it is a die of the
// cantrip's damage, rolled with the hit's by the same attacker.
func TestTheMinimumOfADamageDieCountsTheSecondDamage(t *testing.T) {
	t.Parallel()
	a := weaponCantripParty(t, secondWizard())
	a.giveFeat(t, a.toren, a.namedFeat(t, "Brasa Firme", minimumDamage("6", "damage-type:fire")))
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3},
		players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		reveal:  []string{"Goblin"},
		at:      map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {4, 4}, "Brisa": {8, 8}},
	})
	hit := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15))
	a.h.roller.queue(3, 4, 1)
	res := a.mustDamage(t, a.caio, e, hit.GetPendingDamage().GetId(), second(a.id(t, "Pensantus")))
	if got := res.GetCastPendingDamages(); len(got) != 1 || got[0].GetAmount() != 9 {
		t.Errorf("the second damage = %v, want the die of 1 counted as 6, plus 3", got)
	}
}

// One undo takes back the roll of both damages.
func TestUndoKindDamageRolledSecondCreature(t *testing.T) {
	t.Parallel()
	a, e := weaponDuel(t, secondWizard(), 1)
	a.moveTo(t, e, "Pensantus", 4, 4)
	w := newUndoWatch(t, a)
	var pending string
	w.run(t, "the cantrip's attack", nil, func() {
		a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15))
	})
	pending = a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15)).GetPendingDamage().GetId()
	w.run(t, "the two damages", nil, func() {
		a.h.roller.queue(3, 4, 5)
		a.mustDamage(t, a.caio, e, pending, second(a.id(t, "Pensantus")))
	})
}
