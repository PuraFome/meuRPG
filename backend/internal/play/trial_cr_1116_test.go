package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Jack of All Trades in the Counterspell check (#1116). SRD 5.1, Bard, Jack of All Trades: half the
// proficiency bonus, rounded down, is added to any ability check that does not already include the
// proficiency bonus. SRD 5.1, Counterspell: against a spell of a higher level than the slot, the caster
// makes an ability check with its spellcasting ability, DC 10 + the spell's level. A bard has Counterspell
// through Magical Secrets (the College of Lore's at level 6, the bard's own at level 10). These tests need
// the database (MEURPG_TEST_DATABASE_URL).

// jackCase is a bard that counters a spell above its slot.
type jackCase struct {
	name string
	// bardLevel is the bard's level, a Lore bard with Charisma 17 and the human's +1: 18, modifier +4.
	bardLevel int32
	// mageLevel and spellSlot are the enemy wizard's level and the slot it casts Magic Missile with.
	mageLevel, spellSlot int32
	// dc is 10 plus the level of the spell cast; bonus is the Charisma modifier +4 plus half the
	// proficiency bonus rounded down.
	dc, bonus int32
}

// jackCases: the bard's proficiency bonus is +3 at levels 5 to 8 and +4 at levels 9 to 12.
var jackCases = []jackCase{
	// Level 10: proficiency +4, half is 2; the Magic Missile of the 5th level is DC 15; +4 + 2 = +6.
	{name: "level 10", bardLevel: 10, mageLevel: 9, spellSlot: 5, dc: 15, bonus: 6},
	// Level 6: proficiency +3, half is 1 (rounded down); the Magic Missile of the 4th level is DC 14; +4 + 1 = +5.
	{name: "level 6 rounds half the proficiency down", bardLevel: 6, mageLevel: 7, spellSlot: 4, dc: 14, bonus: 5},
}

// jackFight is counterFight with Brisa a Lore bard of the given level who knows Counterspell, and the
// Mago Sombrio a wizard of mageLevel.
func jackFight(t *testing.T, c jackCase) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, abilities(10, 14, 12, 10, 8), nil, []string{fireBolt})
		sheet := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: abilities(10, 14, 12, 10, 17), RaceKey: "race:human", Classes: []*charactersv1.ClassLevel{classLevel("class:bard", c.bardLevel, "subclass:lore")},
			WeaponKeys: []string{rapier}, KnownSpellKeys: []string{counterspellSpell},
		}}}
		res, err := a.bia.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
			CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, Name: "Brisa", Sheet: sheet,
		}))
		if err != nil {
			t.Fatalf("CreateCharacter(Brisa) error = %v", err)
		}
		a.bri = res.Msg.GetCharacter()
	})
	id := a.master.bossCaster(t, a.campaignID, "Mago Sombrio", c.mageLevel, []string{fireBolt}, []string{magicMissileSpell}, []string{magicMissileSpell})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: id}}, npcRolls: []int{20}, reveal: []string{"Mago Sombrio"},
		at:      map[string][2]int32{"Mago Sombrio": {2, 5}, "Pensantus": {5, 5}, "Toren": {6, 5}, "Brisa": {5, 6}},
		players: map[string]int32{"Pensantus": 10, "Toren": 9, "Brisa": 8},
	})
	return a, e
}

// slotEffectOf is the master's slot effect of the slot level in a Counterspell window, or nil.
func slotEffectOf(w *playv1.ReactionWindow, level int32) *playv1.SlotEffect {
	for _, se := range w.GetTrigger().GetSlotEffects() {
		if se.GetSlot().GetLevel() == level {
			return se
		}
	}
	return nil
}

// The master reads the bard's bonus on the check: Charisma plus Jack of All Trades.
func TestCounterspellCheckOfABardAddsJackOfAllTrades(t *testing.T) {
	t.Parallel()
	for _, c := range jackCases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			a, e := jackFight(t, c)
			held, err := a.cast(t, a.master, e, "Mago Sombrio", magicMissileSpell, slotOfLevel(c.spellSlot), []*playv1.SpellTarget{darts(a, t, "Toren", 3+c.spellSlot-1)}, noCastRoll)
			if err != nil || held.GetCast() != nil {
				t.Fatalf("CastSpell() = %v, %v; want the cast held", held, err)
			}
			mw := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_COUNTERSPELL)
			se := slotEffectOf(mw, 3)
			if se == nil || se.GetNoCheck() || se.GetCheckDc() != c.dc || se.GetCheckBonus() != c.bonus {
				t.Errorf("the 3rd-level slot's effect = %v, want a check against DC %d with +%d", se, c.dc, c.bonus)
			}
		})
	}
}

// The check itself: a d20 of 9 makes the total exactly the DC with Jack of All Trades (9 + the bonus), and
// the spell is countered; without it the total is one or two short and the spell goes through.
func TestCounterspellCheckOfABardCountersWithJackOfAllTrades(t *testing.T) {
	t.Parallel()
	for _, c := range jackCases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			a, e := jackFight(t, c)
			if _, err := a.cast(t, a.master, e, "Mago Sombrio", magicMissileSpell, slotOfLevel(c.spellSlot), []*playv1.SpellTarget{darts(a, t, "Toren", 3+c.spellSlot-1)}, noCastRoll); err != nil {
				t.Fatalf("CastSpell() error = %v", err)
			}
			w := a.windowOf(t, a.bia, playv1.ReactionKind_REACTION_KIND_COUNTERSPELL)
			if w == nil {
				t.Fatal("no Counterspell window for Brisa")
			}
			a.h.roller.queue(9)
			res := a.mustAnswer(t, a.bia, e, w.GetId(), func(r *playv1.AnswerReactionRequest) {
				useAnswer(3)(r)
				r.Roll = &playv1.AnswerReactionRequest_RollInApp{RollInApp: true}
			})
			cs := res.GetResult().GetCounterspell()
			if cs.GetCheckDc() != c.dc || cs.GetCheck().GetModifier() != c.bonus || cs.GetCheck().GetTotal() != 9+c.bonus || !cs.GetCountered() {
				t.Errorf("result = %v, want a d20 of 9 with +%d (%d) against DC %d: the spell countered", cs, c.bonus, 9+c.bonus, c.dc)
			}
		})
	}
}

// CONTRAST: a wizard's check is its Intelligence modifier only. Pensantus, a gnome wizard of the 5th level
// (Intelligence 16 and the gnome's +2: 18, modifier +4), has no Jack of All Trades: the window shows +4 and
// a d20 of 10 totals 14 against the DC 14 of a 4th-level spell.
func TestCounterspellCheckOfAWizardIsItsIntelligenceModifierOnly(t *testing.T) {
	t.Parallel()
	a, e, w := upcastWindow(t)
	if se := slotEffectOf(a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_COUNTERSPELL), 3); se == nil || se.GetCheckDc() != 14 || se.GetCheckBonus() != 4 {
		t.Errorf("the 3rd-level slot's effect = %v, want a check against DC 14 with +4", se)
	}
	a.h.roller.queue(10)
	res := a.mustAnswer(t, a.ana, e, w.GetId(), func(r *playv1.AnswerReactionRequest) {
		useAnswer(3)(r)
		r.Roll = &playv1.AnswerReactionRequest_RollInApp{RollInApp: true}
	})
	if cs := res.GetResult().GetCounterspell(); cs.GetCheck().GetModifier() != 4 || cs.GetCheck().GetTotal() != 14 {
		t.Errorf("result = %v, want a d20 of 10 with +4 (14)", cs)
	}
}

// The check's bonus reaches the log: a bard of the 10th level that rolls a d20 of 8 makes 8 + 6 = 14 against DC 15
// and fails; the master's log says the total (a "teste de habilidade 14 contra CD 15").
func TestCounterspellCheckOfABardIsInTheLog(t *testing.T) {
	t.Parallel()
	a, e := jackFight(t, jackCases[0])
	if _, err := a.cast(t, a.master, e, "Mago Sombrio", magicMissileSpell, slotOfLevel(5), []*playv1.SpellTarget{darts(a, t, "Toren", 7)}, noCastRoll); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	w := a.windowOf(t, a.bia, playv1.ReactionKind_REACTION_KIND_COUNTERSPELL)
	if w == nil {
		t.Fatal("no Counterspell window for Brisa")
	}
	a.h.roller.queue(8)
	a.mustAnswer(t, a.bia, e, w.GetId(), func(r *playv1.AnswerReactionRequest) {
		useAnswer(3)(r)
		r.Roll = &playv1.AnswerReactionRequest_RollInApp{RollInApp: true}
	})
	if !a.logSays(t, a.master, e, "teste de habilidade 14 contra CD 15") {
		t.Error("the master's log does not say the check made 14 against DC 15")
	}
}

// A reactor that is not a player's character reads the bonus too: the master's Lore bard of the 10th level (Charisma
// 17 and the human's +1: +4, Jack of All Trades +2) counters the wizard Pensantus's Magic Missile of the 4th
// level with a 3rd-level slot, DC 14; the master answers with a d20 of 9 and the check is 9 + 6 = 15.
func TestCounterspellCheckOfAnNPCBardAddsJackOfAllTrades(t *testing.T) {
	t.Parallel()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 7, abilities(10, 14, 12, 10, 8), nil, []string{fireBolt},
			[]string{magicMissileSpell}, []string{magicMissileSpell})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, abilities(10, 16, 14, 10, 8), []string{rapier}, nil)
	})
	sheet := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
		BaseScores: abilities(10, 14, 12, 10, 17), RaceKey: "race:human", Classes: []*charactersv1.ClassLevel{classLevel("class:bard", 10, "subclass:lore")},
		KnownSpellKeys: []string{counterspellSpell},
	}}}
	made, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_BOSS, Name: "Bardo Sombrio", Sheet: sheet,
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(Bardo Sombrio) error = %v", err)
	}
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: made.Msg.GetCharacter().GetId()}}, npcRolls: []int{20}, reveal: []string{"Bardo Sombrio"},
		at:      map[string][2]int32{"Bardo Sombrio": {2, 5}, "Pensantus": {5, 5}, "Toren": {6, 5}, "Brisa": {5, 6}},
		players: map[string]int32{"Pensantus": 10, "Toren": 9, "Brisa": 8},
	})
	e = a.passTo(t, e, "Pensantus")
	if _, err := a.cast(t, a.ana, e, "Pensantus", magicMissileSpell, slotOfLevel(4), []*playv1.SpellTarget{darts(a, t, "Toren", 6)}, noCastRoll); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_COUNTERSPELL)
	if se := slotEffectOf(w, 3); se == nil || se.GetCheckDc() != 14 || se.GetCheckBonus() != 6 {
		t.Errorf("the 3rd-level slot's effect = %v, want a check against DC 14 with +6", se)
	}
	a.h.roller.queue(9)
	res := a.mustAnswer(t, a.master, e, w.GetId(), func(r *playv1.AnswerReactionRequest) {
		useAnswer(3)(r)
		r.Roll = &playv1.AnswerReactionRequest_RollInApp{RollInApp: true}
	})
	if cs := res.GetResult().GetCounterspell(); cs.GetCheck().GetModifier() != 6 || cs.GetCheck().GetTotal() != 15 || !cs.GetCountered() {
		t.Errorf("result = %v, want a d20 of 9 with +6 (15) against DC 14: the spell countered", cs)
	}
}
