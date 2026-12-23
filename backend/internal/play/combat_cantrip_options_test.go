package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// An always-on spell_modifier bonus_damage of a table feature on cantrips, mostly on the ones that roll to hit
// (RollAttack). The names are invented.

// cantripCaster is who Pensantus is in newCantripTable.
type cantripCaster struct {
	class       string
	subLevel    int32 // the class level that gives the subclass
	level       int32
	raceKey     string
	cantripKeys []string
	bonusType   string // the damage type of the feature's bonus; empty is the cantrip's own
}

var (
	focusWizard  = cantripCaster{class: "class:wizard", subLevel: 2, level: 3, raceKey: "race:gnome", cantripKeys: []string{fireBolt, acidSplash}}
	focusWarlock = cantripCaster{class: "class:warlock", subLevel: 1, level: 5, raceKey: "race:human", cantripKeys: []string{blast}}
)

// newCantripTable makes Pensantus with a table subclass whose feature adds 3 to the damage of his cantrips, always on.
func newCantripTable(t *testing.T, who cantripCaster) *armed {
	t.Helper()
	return newArmedWith(t, func(a *armed) {
		sub := &rulesv1.TableSubclass{
			NamePt: "Guardião do Foco", ClassKey: who.class, DescPt: []string{"Focos."},
			Levels: []*rulesv1.TableSubclassLevel{{Level: who.subLevel, Features: []*rulesv1.TableFeature{{
				NamePt: "Foco Ardente", DescPt: []string{"Opção de magia."},
				Effects: []*rulesv1.TableEffect{{Type: "spell_modifier", AppliesTo: rules.SpellAppliesCantrip, SpellChange: rules.SpellChangeBonusDamage, Value: "3", DamageType: who.bonusType}},
			}}}},
		}
		res, err := a.master.table.CreateTableEntry(t.Context(), connect.NewRequest(&rulesv1.CreateTableEntryRequest{
			CampaignId: a.campaignID, Body: &rulesv1.CreateTableEntryRequest_TableSubclass{TableSubclass: sub},
		}))
		if err != nil {
			t.Fatalf("CreateTableEntry() error = %v", err)
		}
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		cl := classLevel(who.class, who.level, res.Msg.GetEntry().GetKey())
		sheet := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 16},
			RaceKey:    who.raceKey, Classes: []*charactersv1.ClassLevel{cl}, CantripKeys: who.cantripKeys,
		}}}
		made, err := a.ana.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
			CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, Name: "Pensantus", Sheet: sheet,
		}))
		if err != nil {
			t.Fatalf("CreateCharacter(Pensantus) error = %v", err)
		}
		a.pens = made.Msg.GetCharacter()
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, abilities(10, 16, 14, 10, 8), []string{rapier}, nil)
	})
}

// focusFight starts with Pensantus on turn and the Capitão (CA 18, 27 hit points) in sight, 30 ft away, nobody next to him.
func (a *armed) focusFight(t *testing.T) *playv1.Encounter {
	t.Helper()
	return a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.capitao.GetId(), Hidden: new(false)}},
		npcRolls: []int{1},
		players:  map[string]int32{"Pensantus": 20, "Toren": 15, "Brisa": 10},
		at:       map[string][2]int32{"Pensantus": {10, 3}, "Capitão Goblin": {4, 3}, "Toren": {3, 8}, "Brisa": {8, 8}},
	})
}

// loggedDamage is the damage amount of each of Pensantus's attacks in the log, in the log's order.
func (a *armed) loggedDamage(t *testing.T, e *playv1.Encounter) []int32 {
	t.Helper()
	var out []int32
	for _, r := range a.log(t, a.master, e).GetRounds() {
		for _, en := range r.GetEntries() {
			if en.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_ATTACK && en.GetActorLabel() == "Pensantus" {
				out = append(out, en.GetDamage().GetAmount())
			}
		}
	}
	return out
}

func wantPendingWithBonus(t *testing.T, p *playv1.PendingDamage, dice int32) {
	t.Helper()
	if p.GetDiceCount() != dice || p.GetDiceSides() != 10 || p.GetBonus() != 3 {
		t.Fatalf("pending damage = %dd%d%+d, want %dd10+3", p.GetDiceCount(), p.GetDiceSides(), p.GetBonus(), dice)
	}
}

func wantRolledWithBonus(t *testing.T, p *playv1.PendingDamage, amount int32) {
	t.Helper()
	if p.GetAmount() != amount || p.GetRoll().GetModifier() != 3 || p.GetRoll().GetTotal() != amount {
		t.Fatalf("damage = %d (roll %v), want %d with a modifier of 3", p.GetAmount(), p.GetRoll(), amount)
	}
}

func TestACantripsAttackLineAndTurnOptionsCarryTheAlwaysOnBonus(t *testing.T) {
	t.Parallel()
	g := newCantripTable(t, focusWizard)
	e := g.focusFight(t)
	var sheet *rulesv1.Attack
	for _, at := range g.pens.GetDerived().GetAttacks() {
		if at.GetKey() == fireBolt {
			sheet = at
		}
	}
	option := attackOption(g.mustOptions(t, g.ana, e, "Pensantus"), fireBolt).GetAttack()
	for name, at := range map[string]*rulesv1.Attack{"the sheet's line": sheet, "the turn's option": option} {
		d := at.GetDamageDice()
		if at.GetDamage() != "1d10+3" || d.GetCount() != 1 || d.GetSides() != 10 || d.GetBonus() != 3 || at.GetSpellDice() != "1d10" {
			t.Errorf("%s: damage %q (dice %v, spell dice %q), want 1d10+3 and plain dice 1d10", name, at.GetDamage(), d, at.GetSpellDice())
		}
	}
}

func TestAFireBoltHitAddsTheAlwaysOnBonus(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		face        int32
		outcome     playv1.AttackOutcome
		dice        int32
		queued      []int
		roll        func(*playv1.RollDamageRequest)
		amount      int32
		refusedSums []int32 // typed sums outside the dice alone
	}{
		{"rolled in the app", 15, hit, 1, []int{4}, inAppDamage, 7, nil},
		{"typed dice", 15, hit, 1, nil, typedDamage(6), 9, []int32{0, 11}},
		{"a critical rolled in the app", 20, crit, 2, []int{4, 6}, inAppDamage, 13, nil},
		{"a critical with typed dice", 20, crit, 2, nil, typedDamage(12), 15, []int32{1, 21}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := newCantripTable(t, focusWizard)
			e := g.focusFight(t)
			pending := wantHit(t, tc.name, g.mustAttack(t, g.ana, e, "Pensantus", fireBolt, "Capitão Goblin", d20(tc.face)), tc.outcome)
			wantPendingWithBonus(t, pending, tc.dice)
			for _, sum := range tc.refusedSums {
				if _, err := g.damage(t, g.ana, e, pending.GetId(), typedDamage(sum)); connect.CodeOf(err) != connect.CodeInvalidArgument {
					t.Errorf("typed_sum %d = %v, want invalid_argument", sum, err)
				}
			}
			g.h.roller.queue(tc.queued...)
			wantRolledWithBonus(t, g.mustDamage(t, g.ana, e, pending.GetId(), tc.roll).GetPendingDamage(), tc.amount)
			if got := g.loggedDamage(t, e); len(got) != 1 || got[0] != tc.amount {
				t.Errorf("logged damage = %v, want [%d]", got, tc.amount)
			}
			if cur, _, _ := g.hp(t, "Capitão Goblin"); cur != 27-tc.amount {
				t.Errorf("the Capitão has %d PV, want %d", cur, 27-tc.amount)
			}
		})
	}
}

func TestEveryEldritchBlastBeamAddsTheAlwaysOnBonus(t *testing.T) {
	t.Parallel()
	g := newCantripTable(t, focusWarlock)
	e := g.focusFight(t)
	for _, face := range []int{4, 5} {
		pending := wantHit(t, "beam", g.mustAttack(t, g.ana, e, "Pensantus", blast, "Capitão Goblin", d20(15)), hit)
		wantPendingWithBonus(t, pending, 1)
		g.h.roller.queue(face)
		wantRolledWithBonus(t, g.mustDamage(t, g.ana, e, pending.GetId(), inAppDamage).GetPendingDamage(), int32(face)+3)
	}
	if cur, _, _ := g.hp(t, "Capitão Goblin"); cur != 27-7-8 {
		t.Errorf("the Capitão has %d PV, want %d", cur, 27-7-8)
	}
}

func TestTheUndoOfACantripsDamageWithTheBonusRollsItAgainWithIt(t *testing.T) {
	t.Parallel()
	g := newCantripTable(t, focusWizard)
	e := g.focusFight(t)
	pending := wantHit(t, "fire bolt", g.mustAttack(t, g.ana, e, "Pensantus", fireBolt, "Capitão Goblin", d20(15)), hit)
	g.undoes(t, "the damage of Fire Bolt", func() {
		g.h.roller.queue(4)
		wantRolledWithBonus(t, g.mustDamage(t, g.ana, e, pending.GetId(), inAppDamage).GetPendingDamage(), 7)
	})
	if cur, _, _ := g.hp(t, "Capitão Goblin"); cur != 27 {
		t.Errorf("the Capitão has %d PV after the undo, want 27", cur)
	}
	g.h.roller.queue(5)
	wantRolledWithBonus(t, g.mustDamage(t, g.ana, e, pending.GetId(), inAppDamage).GetPendingDamage(), 8)
}

// The damage a cast rolls is what it was before the sheet's line carried the option: the bonus is on it once.
func TestACantripWithASavingThrowAddsTheAlwaysOnBonusOnce(t *testing.T) {
	t.Parallel()
	g := newCantripTable(t, focusWizard)
	e := g.focusFight(t)
	for _, at := range g.pens.GetDerived().GetAttacks() {
		if at.GetKey() == acidSplash && at.GetDamage() != "1d6+3" {
			t.Errorf("the sheet's line = %q, want 1d6+3", at.GetDamage())
		}
	}
	g.h.roller.queue(2) // the Capitão's save
	cast := g.mustCast(t, g.ana, e, "Pensantus", acidSplash, nil, g.at(t, "Capitão Goblin"), noCastRoll)
	p := pendingOf(cast, "damage-type:acid")
	if p == nil || len(cast.GetCast().GetPendingDamages()) != 1 || p.GetDiceCount() != 1 || p.GetDiceSides() != 6 || p.GetBonus() != 3 {
		t.Fatalf("pending damages = %v, want one of 1d6+3 acid", cast.GetCast().GetPendingDamages())
	}
	g.h.roller.queue(4)
	wantRolledWithBonus(t, g.mustDamage(t, g.ana, e, p.GetId(), inAppDamage).GetPendingDamage(), 7)
}

var coldFocus = cantripCaster{class: "class:wizard", subLevel: 2, level: 3, raceKey: "race:gnome", cantripKeys: []string{fireBolt}, bonusType: "damage-type:cold"}

// loggedParts are the parts of the damage of Pensantus's last attack in the log.
func (a *armed) loggedParts(t *testing.T, e *playv1.Encounter) (parts []*playv1.DamagePartRoll) {
	t.Helper()
	for _, r := range a.log(t, a.master, e).GetRounds() {
		for _, en := range r.GetEntries() {
			if en.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_ATTACK && en.GetActorLabel() == "Pensantus" {
				parts = en.GetDamage().GetParts()
			}
		}
	}
	return parts
}

// wantColdBonusOnTheLines checks the sheet's line and the turn option: plain fire dice and a cold part of 3.
func (a *armed) wantColdBonusOnTheLines(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	var sheet *rulesv1.Attack
	for _, at := range a.pens.GetDerived().GetAttacks() {
		if at.GetKey() == fireBolt {
			sheet = at
		}
	}
	option := attackOption(a.mustOptions(t, a.ana, e, "Pensantus"), fireBolt).GetAttack()
	for name, at := range map[string]*rulesv1.Attack{"the sheet's line": sheet, "the turn's option": option} {
		parts := at.GetBonusParts()
		if at.GetDamage() != "1d10" || len(parts) != 1 || parts[0].GetAmount() != 3 || parts[0].GetDamageTypeKey() != "damage-type:cold" || parts[0].GetDamageTypePt() == "" {
			t.Errorf("%s: damage %q, bonus parts %v, want 1d10 and 3 of cold", name, at.GetDamage(), parts)
		}
	}
}

func TestACantripsBonusOfAnotherTypeIsAPartOfItsOwn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		tiefling  bool // the target resists fire, not cold
		face      int32
		outcome   playv1.AttackOutcome
		faces     []int
		fire, all int32
	}{
		{"a hit", false, 15, hit, []int{4}, 4, 7},
		{"a critical", false, 20, crit, []int{4, 6}, 10, 13},
		{"a target that resists the cantrip's type", true, 15, hit, []int{5}, 5, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := newCantripTable(t, coldFocus)
			target, e := g.coldFight(t, tc.tiefling)
			g.wantColdBonusOnTheLines(t, e)
			before, _, _ := g.hp(t, target)
			pending := wantHit(t, tc.name, g.mustAttack(t, g.ana, e, "Pensantus", fireBolt, target, d20(tc.face)), tc.outcome)
			if p := pending.GetParts(); len(p) != 2 || p[1].GetFlat() != 3 || p[1].GetDamageTypeKey() != "damage-type:cold" || pending.GetBonus() != 0 {
				t.Fatalf("pending damage = %v, want the fire dice and a cold part of 3", pending)
			}
			g.h.roller.queue(tc.faces...)
			rolled := g.mustDamage(t, g.ana, e, pending.GetId(), inAppDamage).GetPendingDamage()
			logged := g.loggedParts(t, e)
			for name, rolls := range map[string][]*playv1.DamagePartRoll{"the roll": rolled.GetPartRolls(), "the log": logged} {
				if len(rolls) != 2 || rolls[0].GetSum() != tc.fire-rolls[0].GetFlat() || rolls[1].GetFlat() != 3 || rolls[1].GetDamageTypeKey() != "damage-type:cold" {
					t.Errorf("%s: parts = %v, want %d of fire and 3 of cold", name, rolls, tc.fire)
				}
			}
			if after, _, _ := g.hp(t, target); before-after != tc.all {
				t.Errorf("%s lost %d PV, want %d", target, before-after, tc.all)
			}
		})
	}
}

// coldFight is focusFight, with a tiefling enemy in the Capitão's place when the target is to resist fire.
func (a *armed) coldFight(t *testing.T, tiefling bool) (target string, e *playv1.Encounter) {
	t.Helper()
	if !tiefling {
		return "Capitão Goblin", a.focusFight(t)
	}
	res, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: "Brasa",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: abilities(10, 10, 14, 10, 8), RaceKey: "race:tiefling", Classes: []*charactersv1.ClassLevel{classLevel("class:fighter", 2, "")},
		}}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(Brasa) error = %v", err)
	}
	return "Brasa", a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: res.Msg.GetCharacter().GetId(), Hidden: new(false)}},
		npcRolls: []int{1},
		players:  map[string]int32{"Pensantus": 20, "Toren": 15, "Brisa": 10},
		at:       map[string][2]int32{"Pensantus": {10, 3}, "Brasa": {4, 3}, "Toren": {3, 8}, "Brisa": {8, 8}},
	})
}
