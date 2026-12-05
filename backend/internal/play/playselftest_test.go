package play

import (
	"encoding/json"
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/scenariotest"
)

// The self-tests of the reads: each sets a state up, reads it back through the runner's read code and compares it
// with a value that an existing test of the engine asserts, named in the comment of the self-test.

const (
	selfHero  = `{"label":"hero","classes":[{"class":"class:fighter","level":1}],"race":"race:human"`
	selfFoe   = `{"label":"foe","basic":{"hp":40,"ac":12,"speed_ft":30,"attacks":[{"name":"Claw","bonus":2,"dice":"1d4","damage_bonus":0,"type":"damage-type:slashing","range_ft":5}]}`
	selfOrder = `"combat":true,"order":["hero","foe"]`
)

// selfSide reads a side written as the scenarios write it.
func selfSide(t *testing.T, raw string) scenariotest.PlaySide {
	t.Helper()
	var side scenariotest.PlaySide
	if err := json.Unmarshal([]byte(raw), &side); err != nil {
		t.Fatalf("the self-test's side: %v", err)
	}
	return side
}

// selfRun builds the side on a scenario harness, plays its before steps and gives the run to f.
func selfRun(t *testing.T, raw string, f func(p *playRun)) {
	t.Helper()
	content, err := testRules()
	if err != nil {
		t.Fatalf("rules.LoadSRD() error = %v", err)
	}
	p := &playRun{h: newScenarioHarness(t, content), ctx: t.Context(), side: selfSide(t, raw)}
	if err := guard(func() { p.prepare(); f(p) }); err != nil {
		t.Fatal(err)
	}
}

// mustAct plays an act and fails when the app refuses it: a self-test never lets a refused act pass.
func (p *playRun) mustAct(a scenariotest.Act) {
	p.runAct(a)
	if p.actErr != nil {
		playFail("the act %s was refused: %v", a.Name, p.actErr)
	}
}

// endTurnOf ends the turn of the label.
func (p *playRun) endTurnOf(label string) {
	p.mustAct(scenariotest.Act{Name: "end_turn", Args: scenariotest.ActArgs{Who: label}})
}

// readOf takes a read and returns one field of it.
func (p *playRun) readOf(read string, sel map[string]any, field string) any {
	return p.observe(scenariotest.PlayExpect{Read: read, Sel: sel})[field]
}

// wantRead fails the test when the field of the read is not the value.
func wantRead(t *testing.T, p *playRun, read string, sel map[string]any, field string, want any) {
	t.Helper()
	if got := p.readOf(read, sel, field); !sameJSONValue(got, selfJSON(t, want)) {
		t.Errorf("read %s %v: %s = %v, want %v", read, sel, field, got, want)
	}
}

func selfJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// effectsRead lists the effects the read gives for the hero, as the maps of the read.
func effectsRead(p *playRun) []map[string]any {
	list, _ := p.readOf("effects", map[string]any{"who": "hero"}, "value").([]map[string]any)
	return list
}

// TestPlayReadEffectsMatchesLastingEffectsTest sets the effect as TestAnEffectWithARoundsDurationCountsDownAndEndsAtTheStartOfTheNamedTurn
// does (2 rounds left) and as TestTheSameSpellOnATargetReplacesTheFirst does (one effect, 9 rounds left).
func TestPlayReadEffectsMatchesLastingEffectsTest(t *testing.T) {
	t.Parallel()
	side := `{"setup":{` + selfOrder + `,"party":[` + selfHero + `}],"creatures":[` + selfFoe + `}]},
	"before":[{"add_effect":{"targets":["hero"],"key":"spell:bless","duration":{"kind":"rounds","rounds":2,"anchor":"hero"}}}]}`
	selfRun(t, side, func(p *playRun) {
		got := effectsRead(p)
		if len(got) != 1 || got[0]["source"] != "spell:bless" || got[0]["rounds_left"] != 2 || got[0]["duration"] != "rounds" {
			t.Errorf("the effects = %v, want one bless of 2 rounds left", got)
		}
		p.mustAct(scenariotest.Act{Name: "add_effect", Args: scenariotest.ActArgs{
			Targets: []scenariotest.CastTarget{{Label: "hero"}}, Key: "spell:bless", Duration: &scenariotest.EffectDuration{Kind: "rounds", Rounds: 9, Anchor: "hero"},
		}})
		if got := effectsRead(p); len(got) != 1 || got[0]["rounds_left"] != 9 {
			t.Errorf("after the second add the effects = %v, want one with 9 rounds left", got)
		}
	})
}

// TestPlayReadTerrainAndMoveCostMatchTheCrawlOverRubbleTest: combat_move_surface_test.go (the test that has Toren crawl 10 ft over rubble)
// asserts 100+100+100 dft used, the line, the rubble of two squares and the crawl.
func TestPlayReadTerrainAndMoveCostMatchTheCrawlOverRubbleTest(t *testing.T) {
	t.Parallel()
	side := `{"setup":{` + selfOrder + `,"map":{"columns":20,"rows":10,"difficult":[[7,7],[8,7]]},
	"party":[` + selfHero + `,"at":[6,7],"conditions":["condition:prone"]}],"creatures":[` + selfFoe + `,"at":[15,2]}]}}`
	selfRun(t, side, func(p *playRun) {
		wantRead(t, p, "terrain", map[string]any{"at": []any{7.0, 7.0}}, "difficult", true)
		wantRead(t, p, "terrain", map[string]any{"at": []any{6.0, 7.0}}, "difficult", false)
		wantRead(t, p, "move_cost", map[string]any{"who": "hero", "to": []any{8.0, 7.0}}, "cost", 300)
	})
}

// selfCast casts a spell as the caster's player, with a point for an area, and fails when the app refuses.
func selfCast(p *playRun, caster, spell string, level int32, origin *playv1.SpellOrigin, targets ...string) {
	req := &playv1.CastSpellRequest{
		CampaignId: p.camp, EncounterId: p.encID, CasterId: p.id(caster), SpellKey: spell, Slot: &playv1.SpellSlot{Level: level}, IdempotencyKey: newKey(),
	}
	if origin != nil {
		req.Area = &playv1.CastSpellRequest_Origin{Origin: origin}
	}
	for _, label := range targets {
		req.Targets = append(req.Targets, &playv1.SpellTarget{CombatantId: p.id(label)})
	}
	playCall(p, p.players[caster].combat.CastSpell, req)
}

// zoneHolds says whether the squares of a zone read hold the square.
func zoneHolds(squares any, col, row int) bool {
	list, _ := squares.([][]int)
	return slices.ContainsFunc(list, func(s []int) bool { return s[0] == col && s[1] == row })
}

// clericSide is a cleric of the seventh level at (5, 7) who prepared Spirit Guardians and Bless, as zoneCave has Toren.
const clericSide = `{"setup":{` + selfOrder + `,"map":"open","party":[{"label":"hero","classes":[{"class":"class:cleric","level":7}],"race":"race:human",
"choices":{"spells_prepared":["spell:spirit-guardians","spell:bless"]},"at":[5,7]}],"creatures":[` + selfFoe + `,"at":[15,2]}]}}`

// TestPlayReadZoneMatchesTheSpiritGuardiansTests: TestSpiritGuardiansLeavesAZoneAroundTheCasterAndHitsNobodyAtCast asserts a sphere of 15 feet
// whose squares hold (5,7) and (8,7) and not (9,7) around the caster at (5,7);
// TestSpiritGuardiansEndsWithTheConcentration asserts no zone once another concentration spell was cast.
func TestPlayReadZoneMatchesTheSpiritGuardiansTests(t *testing.T) {
	t.Parallel()
	selfRun(t, clericSide, func(p *playRun) {
		zone := map[string]any{"spell": "spell:spirit-guardians", "owner": "hero"}
		wantRead(t, p, "zone", zone, "absent", true)
		selfCast(p, "hero", "spell:spirit-guardians", 3, &playv1.SpellOrigin{Col: 5, Row: 7})
		wantRead(t, p, "zone", zone, "shape", "sphere")
		wantRead(t, p, "zone", zone, "size_ft", 15)
		squares := p.readOf("zone", zone, "squares")
		if !zoneHolds(squares, 5, 7) || !zoneHolds(squares, 8, 7) || zoneHolds(squares, 9, 7) {
			t.Errorf("the squares of the zone = %v, want the radius of 3 squares around (5,7)", squares)
		}
		p.endTurnOf("hero")
		p.endTurnOf("foe")
		selfCast(p, "hero", "spell:bless", 1, nil, "hero")
		wantRead(t, p, "zone", zone, "absent", true)
	})
}

// TestPlayReadDeathSavesMatchTheHealingSpellTest: TestHealingSpellRevivesAndResetsDeathSaves has Toren at 0 hit points down, then a death save
// of 5 gives 1 failure and 0 successes.
// The hero went down on its own turn, so its save is rolled at its next turn: both turns end first.
func TestPlayReadDeathSavesMatchTheHealingSpellTest(t *testing.T) {
	t.Parallel()
	side := `{"setup":{` + selfOrder + `,"party":[` + selfHero + `}],"creatures":[` + selfFoe + `}]},
	"before":[{"adjust_vitals":{"who":"hero","hp":0}}],"act":{"death_save":{"who":"hero"}},"dice":["d20:5"]}`
	selfRun(t, side, func(p *playRun) {
		hero := map[string]any{"who": "hero"}
		wantRead(t, p, "state", hero, "value", "down")
		p.endTurnOf("hero")
		p.endTurnOf("foe")
		p.mustAct(p.side.Act)
		wantRead(t, p, "death_saves", map[string]any{"who": "hero", "which": "failures"}, "value", 1)
		wantRead(t, p, "death_saves", map[string]any{"who": "hero", "which": "successes"}, "value", 0)
		wantRead(t, p, "roll", map[string]any{"who": "hero", "kind": "death_save"}, "outcome", "failure")
		wantRead(t, p, "state", hero, "value", "down")
	})
}

// TestPlayReadDoorMatchesTheMoveThroughAClosedDoorTest: TestMR010_AMoveOpensAClosedDoor has the door CLOSED, then open after Toren moves
// through it from (6, 7) to (10, 7) having used 200 dft.
func TestPlayReadDoorMatchesTheMoveThroughAClosedDoorTest(t *testing.T) {
	t.Parallel()
	side := `{"setup":{` + selfOrder + `,"map":"open","party":[` + selfHero + `,"at":[6,7]}],"creatures":[` + selfFoe + `,"at":[15,2]}]},
	"before":[{"set_door":{"at":[8,7],"state":"closed"}}]}`
	selfRun(t, side, func(p *playRun) {
		door := map[string]any{"at": []any{8.0, 7.0}}
		wantRead(t, p, "door", door, "value", "closed")
		playCall(p, p.players["hero"].combat.MoveCombatant, &playv1.MoveCombatantRequest{
			CampaignId: p.camp, EncounterId: p.encID, CombatantId: p.id("hero"), IdempotencyKey: newKey(), Col: 10, Row: 7,
		})
		wantRead(t, p, "door", door, "value", "open")
		wantRead(t, p, "position", map[string]any{"who": "hero"}, "value", []int{10, 7})
		wantRead(t, p, "movement", map[string]any{"who": "hero", "which": "used"}, "value", 200)
	})
}

// TestPlayReadHiddenMatchesTheRevealHiderTest: TestRevealHiderEndsTheHidingForEveryoneAndTheMasterCanUndoIt has a d20 of 19 hide the combatant
// and reads him as hidden (GetHiddenIds holds him).
func TestPlayReadHiddenMatchesTheRevealHiderTest(t *testing.T) {
	t.Parallel()
	side := `{"setup":{` + selfOrder + `,"map":"open","party":[` + selfHero + `,"at":[2,2]}],"creatures":[` + selfFoe + `,"at":[12,2]}]},
	"act":{"hide":{"who":"hero"}},"dice":["d20:19"]}`
	selfRun(t, side, func(p *playRun) {
		wantRead(t, p, "hidden", map[string]any{"who": "hero"}, "value", false)
		p.mustAct(p.side.Act)
		wantRead(t, p, "hidden", map[string]any{"who": "hero"}, "value", true)
		wantRead(t, p, "roll", map[string]any{"who": "hero", "kind": "ability_check"}, "faces", []int{19})
	})
}

// smiteSide is a paladin of the third level next to a bestiary creature, as smiteTable has it, who attacks with a Divine Smite of a first-level slot.
// The dice are the attack, the rapier, the smite's two dice and the extra die, which is rolled against every target.
func smiteSide(creature string) string {
	return `{"setup":{` + selfOrder + `,"map":"open","party":[{"label":"hero","classes":[{"class":"class:paladin","level":3}],"race":"race:human","weapons":["equipment:rapier"],"at":[3,3]}],
	"creatures":[{"label":"foe","monster":"` + creature + `","at":[4,3]}]},
	"act":{"attack":{"who":"hero","target":"foe","weapon":"equipment:rapier","extras":[{"key":"divine-smite","slot":{"level":1}}]}},
	"dice":["d20:15","d8:4","d8:5","d8:6","d8:3"]}`
}

// TestPlayReadDamageMatchesTheSmiteExtraDieTest: TestTheRerollRollsTheSmiteDieAgainEveryTargetAndTheTotalCountsItForTheUndeadOnly has the extra die counted
// against the skeleton only, so the skeleton's damage is the bandit's plus the extra die (3 here).
func TestPlayReadDamageMatchesTheSmiteExtraDieTest(t *testing.T) {
	t.Parallel()
	amounts := map[string]int{}
	for creature, label := range map[string]string{"monster:skeleton": "undead", "monster:bandit": "living"} {
		selfRun(t, smiteSide(creature), func(p *playRun) {
			p.mustAct(p.side.Act)
			amounts[label], _ = p.readOf("damage", map[string]any{"target": "foe"}, "amount").(int)
		})
	}
	if amounts["undead"]-amounts["living"] != 3 {
		t.Errorf("the damage to the undead is %d and to the living %d, want the extra die of 3 more", amounts["undead"], amounts["living"])
	}
}

// TestPlayReadHitDieSpentIsTheDieRolledAndTheModifier has a fighter at 2 hit points spend a d10 that rolls 5:
// the die's face is 5 and the hit points it heals are the face plus the Constitution modifier (no existing test asserts the numbers).
func TestPlayReadHitDieSpentIsTheDieRolledAndTheModifier(t *testing.T) {
	t.Parallel()
	side := `{"setup":{"combat":false,"party":[` + selfHero + `}]},"before":[{"adjust_vitals":{"who":"hero","hp":2}}],
	"act":{"spend_hit_die":{"who":"hero","sides":10}},"dice":["d10:5"]}`
	selfRun(t, side, func(p *playRun) {
		p.mustAct(p.side.Act)
		wantRead(t, p, "hit_die", map[string]any{"who": "hero"}, "face", 5)
		face, _ := p.readOf("hit_die", map[string]any{"who": "hero"}, "face").(int)
		mod, _ := p.readOf("hit_die", map[string]any{"who": "hero"}, "constitution_modifier").(int)
		wantRead(t, p, "hit_die", map[string]any{"who": "hero"}, "healed", max(face+mod, 0))
	})
}

// TestPlayReadCreatureDamageModifiersMatchTheStatBlock reads the skeleton's vulnerabilities, resistances and immunities, as the SRD gives them:
// bludgeoning, none and poison; its condition immunities are exhaustion and poisoned; its Shortsword is +4 and piercing.
func TestPlayReadCreatureDamageModifiersMatchTheStatBlock(t *testing.T) {
	t.Parallel()
	side := `{"setup":{"combat":false,"party":[` + selfHero + `}]}}`
	selfRun(t, side, func(p *playRun) {
		skeleton := func(which string) map[string]any {
			return map[string]any{"monster": "monster:skeleton", "which": which}
		}
		wantRead(t, p, "creature", skeleton("vulnerabilities"), "value", []string{"damage-type:bludgeoning"})
		wantRead(t, p, "creature", skeleton("resistances"), "value", []string{})
		wantRead(t, p, "creature", skeleton("immunities"), "value", []string{"damage-type:poison"})
		wantRead(t, p, "creature", skeleton("condition_immunities"), "value", []string{"condition:exhaustion", "condition:poisoned"})
		attack := map[string]any{"monster": "monster:skeleton", "which": "attack", "name": "Shortsword"}
		wantRead(t, p, "creature", attack, "bonus", 4)
		wantRead(t, p, "creature", attack, "type", "damage-type:piercing")
	})
}
