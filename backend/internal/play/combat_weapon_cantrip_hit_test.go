package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The attack of a cantrip made with a weapon: the weapon's attack, with the spell's dice on a hit. The
// names are invented.

const boneKey = "spell:frio-nos-ossos@mesa"

const (
	emberDagger = emberKey + "@equipment:dagger"
	emberGlaive = emberKey + "@equipment:glaive"
	boneDagger  = boneKey + "@equipment:dagger"
	boneGlaive  = boneKey + "@equipment:glaive"
)

// weaponHero is Toren's sheet in duel: the classes, the weapons and the armor.
type weaponHero struct {
	classes []*charactersv1.ClassLevel
	weapons []string
	armor   string
	highElf bool // a high elf, whose race grants Lâmina de Brasa; the sheet types no cantrip
	second  bool // the cantrips also hurt a second creature within 5 ft (1d8 + the modifier of fire)
	// traits are the effects of a table race the hero is of, and enchanter makes Pensantus cast Magic Weapon.
	traits    []*rulesv1.TableEffect
	enchanter bool
	// mirrorer makes Pensantus cast Mirror Image, and onMove marks the target hit (1d8 of thunder when it moves).
	mirrorer, onMove bool
}

// swordMage is a fighter 5 (Extra Attack) and wizard 1: character level 6, one die of each cantrip.
func swordMage(weapons ...string) weaponHero {
	return weaponHero{classes: []*charactersv1.ClassLevel{{ClassKey: "class:fighter", Level: 5}, {ClassKey: "class:wizard", Level: 1}}, weapons: weapons}
}

func plainWizard(level int32) weaponHero {
	return weaponHero{classes: []*charactersv1.ClassLevel{{ClassKey: "class:wizard", Level: level}}, weapons: []string{"equipment:dagger"}}
}

// weaponCantripParty is the party with Toren as the hero, knowing Lâmina de Brasa (touch, thunder) and Frio nos
// Ossos (30 ft, cold), each adding one d8 on a hit from character level 5 and one more at each tier.
func weaponCantripParty(t *testing.T, h weaponHero) *armed {
	t.Helper()
	return newArmedWith(t, func(a *armed) {
		h.createCantrips(t, a)
		var styles []string
		if h.classes[0].GetClassKey() == "class:fighter" {
			styles = []string{"feature:fighter-fighting-style-defense"}
		}
		race, subrace, cantrips := "race:human", "", []string{emberKey, boneKey}
		if h.highElf {
			race, subrace, cantrips = "race:elf", "subrace:high-elf", nil
			styles = append(styles, rules.ScopedChoice("trait:high-elf-cantrip", emberKey))
		}
		if h.traits != nil {
			race = riderRace(t, a, h.traits...)
		}
		res, err := a.caio.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
			CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, Name: "Toren",
			Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
				BaseScores: &rulesv1.AbilityScores{Strength: 16, Dexterity: 16, Constitution: 14, Intelligence: 16, Wisdom: 14, Charisma: 8},
				RaceKey:    race, SubraceKey: subrace, Classes: h.classes, WeaponKeys: h.weapons, ArmorKey: h.armor,
				CantripKeys: cantrips, FeatureChoiceKeys: styles,
			}}},
		}))
		if err != nil {
			t.Fatalf("CreateCharacter() error = %v", err)
		}
		a.toren = res.Msg.GetCharacter()
		a.pens = h.pensantus(t, a)
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, abilities(10, 16, 14, 10, 8), []string{rapier}, nil)
	})
}

// createCantrips creates the two table cantrips of the hero's party.
func (h weaponHero) createCantrips(t *testing.T, a *armed) {
	t.Helper()
	for _, s := range []struct {
		name, typ string
		kind      rulesv1.SpellRangeKind
		ft        int32
	}{
		{"Lâmina de Brasa", "damage-type:thunder", rulesv1.SpellRangeKind_SPELL_RANGE_KIND_TOUCH, 0},
		{"Frio nos Ossos", "damage-type:cold", rulesv1.SpellRangeKind_SPELL_RANGE_KIND_RANGED, 30},
	} {
		spell := tableSpell(s.name, 0, "class:wizard", s.kind, tableTarget(rulesv1.TableSpellTargetKind_TABLE_SPELL_TARGET_KIND_CREATURE))
		spell.Range.DistanceFt = s.ft
		spell.WeaponAttack = h.additions(s.typ)
		if _, err := a.master.table.CreateTableEntry(t.Context(), connect.NewRequest(&rulesv1.CreateTableEntryRequest{
			CampaignId: a.campaignID, Body: &rulesv1.CreateTableEntryRequest_TableSpell{TableSpell: spell},
		})); err != nil {
			t.Fatalf("CreateTableEntry(%s) error = %v", s.name, err)
		}
	}
}

// additions is what a cantrip of the damage type adds to its weapon's attack.
func (h weaponHero) additions(damageType string) *rulesv1.TableSpellWeaponAttack {
	w := &rulesv1.TableSpellWeaponAttack{Hit: &rulesv1.TableSpellTierDamage{DamageTypeKey: damageType, PerTier: "1d8"}}
	if h.second {
		w.Second = &rulesv1.TableSpellSecondCreature{WithinFt: 5, Damage: &rulesv1.TableSpellTierDamage{DamageTypeKey: "damage-type:fire", PerTier: "1d8", AddsModifier: true}}
	}
	if h.onMove {
		w.OnMove = &rulesv1.TableSpellTierDamage{DamageTypeKey: damageType, PerTier: "1d8"}
	}
	return w
}

// pensantus is the party's wizard: with Mirror Image, with Magic Weapon or a plain one.
func (h weaponHero) pensantus(t *testing.T, a *armed) *charactersv1.Character {
	t.Helper()
	switch {
	case h.mirrorer:
		return a.mirrorWizard(t)
	case h.enchanter:
		return weaponCaster(t, a)
	}
	return a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, abilities(10, 14, 12, 10, 8), nil, []string{fireBolt})
}

// weaponDuel is a fight on the map with Toren first and the goblin gap squares to his side.
func weaponDuel(t *testing.T, h weaponHero, gap int32) (*armed, *playv1.Encounter) {
	t.Helper()
	a := weaponCantripParty(t, h)
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{3},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Toren": {3, 3}, "Goblin": {3 + gap, 3}, "Pensantus": {10, 3}, "Brisa": {4 + gap, 3}},
	})
	return a, e
}

// wantParts checks the parts of the pending damage, as "key count d sides type" lines.
func wantDamageParts(t *testing.T, p *playv1.PendingDamage, want ...*playv1.DamagePart) {
	t.Helper()
	if len(p.GetParts()) != len(want) {
		t.Fatalf("parts = %v, want %v", p.GetParts(), want)
	}
	for i, w := range want {
		g := p.GetParts()[i]
		if g.GetKey() != w.GetKey() || g.GetDiceCount() != w.GetDiceCount() || g.GetDiceSides() != w.GetDiceSides() ||
			g.GetDamageTypeKey() != w.GetDamageTypeKey() || g.GetDoubled() != w.GetDoubled() {
			t.Errorf("part %d = %v, want %v", i, g, w)
		}
	}
}

func daggerPart(dice int32, doubled bool) *playv1.DamagePart {
	return &playv1.DamagePart{Key: partWeapon, DiceCount: dice, DiceSides: 4, DamageTypeKey: "damage-type:piercing", Doubled: doubled}
}

func emberPart(dice int32, doubled bool) *playv1.DamagePart {
	return &playv1.DamagePart{Key: emberKey, DiceCount: dice, DiceSides: 8, DamageTypeKey: "damage-type:thunder", Doubled: doubled}
}

// The hit adds the spell's dice of the character's level: none at level 1, one at 5, two at 11.
func TestAWeaponCantripHitAddsTheSpellsDiceOfTheLevel(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		level  int32
		dice   int32
		faces  []int
		amount int32
	}{
		{level: 1, dice: 0, faces: []int{3}, amount: 6},
		{level: 5, dice: 1, faces: []int{3, 5}, amount: 11},
		{level: 11, dice: 2, faces: []int{3, 5, 6}, amount: 17},
	} {
		a, e := weaponDuel(t, plainWizard(tc.level), 1)
		p := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15)).GetPendingDamage()
		if tc.dice == 0 {
			if len(p.GetParts()) != 0 {
				t.Errorf("level %d: parts = %v, want the weapon's damage alone", tc.level, p.GetParts())
			}
		} else {
			wantDamageParts(t, p, daggerPart(1, false), emberPart(tc.dice, false))
		}
		a.h.roller.queue(tc.faces...)
		got := a.mustDamage(t, a.caio, e, p.GetId(), inAppDamage).GetPendingDamage()
		if got.GetAmount() != tc.amount {
			t.Errorf("level %d: amount = %d, want %d", tc.level, got.GetAmount(), tc.amount)
		}
	}
}

// A miss adds nothing and costs the action; a critical hit doubles the spell's dice as the weapon's.
func TestAWeaponCantripMissAndCriticalHit(t *testing.T) {
	t.Parallel()
	a, e := weaponDuel(t, plainWizard(5), 1)
	miss := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(2))
	if miss.GetPendingDamage() != nil {
		t.Errorf("a miss opens %v, want no damage", miss.GetPendingDamage())
	}
	if o := attackOption(a.mustOptions(t, a.caio, e, "Toren"), emberDagger); o.GetEnabled() {
		t.Errorf("after the miss: %v, want the action used", o)
	}

	b, eb := weaponDuel(t, plainWizard(5), 1)
	p := b.mustAttack(t, b.caio, eb, "Toren", emberDagger, "Goblin", d20(20)).GetPendingDamage()
	wantDamageParts(t, p, daggerPart(2, true), emberPart(2, true)) // a doubled part counts both sets of dice
	b.h.roller.queue(3, 2, 5, 6)
	if got := b.mustDamage(t, b.caio, eb, p.GetId(), inAppDamage).GetPendingDamage(); got.GetAmount() != 19 {
		t.Errorf("critical amount = %d, want 3 + 2 + 3 and 5 + 6 = 19", got.GetAmount())
	}
}

// With physical dice the player types a sum for the weapon and one for the spell.
func TestAWeaponCantripDamageIsTypedByParts(t *testing.T) {
	t.Parallel()
	a, e := weaponDuel(t, plainWizard(5), 1)
	p := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15)).GetPendingDamage()
	if _, err := a.damage(t, a.caio, e, p.GetId(), typedDamage(7)); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("typed_sum for two groups of dice error = %v, want invalid_argument", err)
	}
	got := a.mustDamage(t, a.caio, e, p.GetId(), typedParts(
		&playv1.TypedPart{PartKey: partWeapon, Sum: 4}, &playv1.TypedPart{PartKey: emberKey, Sum: 8},
	)).GetPendingDamage()
	if got.GetAmount() != 15 {
		t.Errorf("amount = %d, want 4 + 3 + 8 = 15", got.GetAmount())
	}
}

// The spell's part has its own damage type: a storm giant halves the cold and ignores the thunder, and
// takes the dagger whole.
func TestAWeaponCantripPartHasItsOwnResistance(t *testing.T) {
	t.Parallel()
	for row, want := range map[string]int32{boneDagger: 9, emberDagger: 6} {
		a := weaponCantripParty(t, plainWizard(5))
		e := a.start(t, plan{
			npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{1},
			players: map[string]int32{"Toren": 18, "Pensantus": 5, "Brisa": 1},
			reveal:  []string{"Goblin"}, setup: true, theatre: true,
		})
		hidden := false
		res := a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
			r.CreatureKey, r.Count, r.Hidden = "monster:storm-giant", 1, &hidden
		})
		giant := byLabelID(t, res.GetEncounter(), res.GetCombatantIds()[0])
		e = a.passTo(t, a.begin(t, a.get(t, a.master)), "Toren")
		p := a.mustAttack(t, a.caio, e, "Toren", row, giant, d20(15)).GetPendingDamage()
		a.h.roller.queue(3, 6)
		// The master rolls: the answer has the steps, and an applied damage is no longer in the turn's options.
		if got := a.mustDamage(t, a.master, e, p.GetId(), inAppDamage).GetPendingDamage(); got.GetAmountAfterSteps() != want {
			t.Errorf("%s: after the resistances = %d (steps %v), want %d", row, got.GetAmountAfterSteps(), got.GetSteps(), want)
		}
	}
}

// The row reaches the shorter of the spell's distance and the weapon's reach.
func TestAWeaponCantripReachIsTheShorterOfTheTwo(t *testing.T) {
	t.Parallel()
	a, e := weaponDuel(t, swordMage("equipment:dagger", "equipment:glaive"), 2)
	for _, row := range []string{emberDagger, emberGlaive, boneDagger} {
		_, err := a.attack(t, a.caio, e, "Toren", row, "Goblin", d20(15))
		wantBlockedBy(t, row+" at 10 ft", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_TARGET_OUT_OF_REACH)
	}
	a.mustAttack(t, a.caio, e, "Toren", boneGlaive, "Goblin", d20(15))
}

// The cantrip takes the action: no attack of the Attack action and no second-hand attack follows it, and it
// follows none.
func TestAWeaponCantripTakesTheAction(t *testing.T) {
	t.Parallel()
	weapons := swordMage("equipment:shortsword", "equipment:dagger")
	a, e := weaponDuel(t, weapons, 1)
	a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(2))
	for _, key := range []string{"equipment:shortsword", "equipment:dagger", emberDagger} {
		_, err := a.attack(t, a.caio, e, "Toren", key, "Goblin", d20(15))
		wantBlockedBy(t, key+" after the cantrip", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ACTION_USED)
	}

	b, eb := weaponDuel(t, weapons, 1)
	b.mustAttack(t, b.caio, eb, "Toren", "equipment:shortsword", "Goblin", d20(2))
	_, err := b.attack(t, b.caio, eb, "Toren", emberDagger, "Goblin", d20(15))
	wantBlockedBy(t, "the cantrip after an attack", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ACTION_USED)
}

// The cantrip is no opportunity attack, no attack of the extra action, and no spell in armor without
// proficiency.
func TestAWeaponCantripRefusals(t *testing.T) {
	t.Parallel()
	a, e := weaponDuel(t, swordMage("equipment:dagger"), 1)
	a.mustAddEffect(t, e, "spell:haste", []string{"Toren"}, a.rounds(t, 3, "Toren")) // with an extra action to refuse
	_, err := a.attack(t, a.caio, e, "Toren", emberDagger, "Goblin", func(r *playv1.RollAttackRequest) { d20(15)(r); useExtra(r) })
	wantBlockedBy(t, "the extra action", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_EXTRA_ACTION_UNAVAILABLE)
	e = a.passTo(t, e, "Goblin")
	_, err = a.attack(t, a.caio, e, "Toren", emberDagger, "Goblin", func(r *playv1.RollAttackRequest) { d20(15)(r); r.AsReaction = true })
	if connect.CodeOf(err) != connect.CodeInvalidArgument || !strings.Contains(err.Error(), "melee") {
		t.Errorf("opportunity attack error = %v, want invalid_argument: a melee attack", err)
	}

	armored := plainWizard(5)
	armored.armor = "equipment:chain-mail"
	b, eb := weaponDuel(t, armored, 1)
	_, err = b.attack(t, b.caio, eb, "Toren", emberDagger, "Goblin", d20(15))
	wantBlockedBy(t, "armor without proficiency", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ARMOR_NOT_PROFICIENT)
}

// The rest is a weapon attack: Sneak Attack goes on it, beside the spell's part.
func TestAWeaponCantripHitCarriesSneakAttack(t *testing.T) {
	t.Parallel()
	rogue := weaponHero{classes: []*charactersv1.ClassLevel{{ClassKey: "class:rogue", Level: 4}, {ClassKey: "class:wizard", Level: 1}}, weapons: []string{"equipment:dagger"}}
	a, e := weaponDuel(t, rogue, 1) // Brisa stands on the goblin's other side
	p := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15)).GetPendingDamage()
	var keys []string
	for _, d := range p.GetParts() {
		keys = append(keys, d.GetKey())
	}
	if !slices.Equal(keys, []string{partWeapon, "sneak-attack", emberKey}) {
		t.Fatalf("parts = %v, want the weapon, the sneak attack and the spell's", p.GetParts())
	}
	a.h.roller.queue(3, 4, 4, 5)
	if got := a.mustDamage(t, a.caio, e, p.GetId(), inAppDamage).GetPendingDamage(); got.GetAmount() != 19 {
		t.Errorf("amount = %d, want 3 + 3, 4 + 4 and 5 = 19", got.GetAmount())
	}
}

// CastSpell of the spell answers as for an attack cantrip, and spends nothing.
func TestCastSpellDoesNotCastAWeaponCantrip(t *testing.T) {
	t.Parallel()
	a, e := weaponDuel(t, plainWizard(5), 1)
	_, err := a.cast(t, a.caio, e, "Toren", emberKey, nil, nil, noCastRoll)
	if connect.CodeOf(err) != connect.CodeInvalidArgument || !strings.Contains(err.Error(), "use RollAttack") {
		t.Errorf("CastSpell() error = %v, want invalid_argument: use RollAttack", err)
	}
	if o := attackOption(a.mustOptions(t, a.caio, e, "Toren"), emberDagger); !o.GetEnabled() {
		t.Errorf("after the refusal: %v, want the action still free", o)
	}

	bow := plainWizard(5)
	bow.weapons = []string{"equipment:shortbow"}
	b, eb := weaponDuel(t, bow, 1)
	opts := b.mustOptions(t, b.caio, eb, "Toren")
	i := slices.IndexFunc(opts.GetOptions().GetSpells(), func(s *rulesv1.SpellOption) bool { return s.GetSpell().GetKey() == emberKey })
	if i < 0 {
		t.Fatalf("spells = %v, want the cantrip listed", opts.GetOptions().GetSpells())
	}
	if s := opts.GetOptions().GetSpells()[i]; s.GetEnabled() || s.GetReason().GetTextPt() != "Lâmina de Brasa precisa de uma arma corpo a corpo na mão." {
		t.Errorf("with no melee weapon the cantrip is %v, want it off with its reason", s)
	}
	if _, err := b.cast(t, b.caio, eb, "Toren", emberKey, nil, nil, noCastRoll); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("CastSpell() with no melee weapon error = %v, want invalid_argument", err)
	}
	if o := attackOption(b.mustOptions(t, b.caio, eb, "Toren"), "equipment:shortbow"); !o.GetEnabled() {
		t.Errorf("after the refusal: %v, want the action still free", o)
	}
}

// After the cantrip the Attack action was not taken: no grapple and no shove.
func TestAWeaponCantripIsNoAttackActionForAContest(t *testing.T) {
	t.Parallel()
	a, e := weaponDuel(t, swordMage("equipment:dagger"), 1)
	a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(2))
	for _, o := range a.mustOptions(t, a.caio, e, "Toren").GetContestAttackOptions() {
		if o.GetEnabled() || o.GetReason().GetCode() != rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_ACTION_USED {
			t.Errorf("special attack after the cantrip = %v, want the action used", o)
		}
	}
	c := &cx{armed: a, e: e}
	for _, purpose := range []playv1.ContestPurpose{playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE, playv1.ContestPurpose_CONTEST_PURPOSE_SHOVE} {
		_, err := c.startContest(t, a.caio, func(r *playv1.StartContestRequest) {
			r.InitiatorId, r.TargetId, r.Purpose = a.id(t, "Toren"), a.id(t, "Goblin"), purpose
		})
		wantBlockedBy(t, purpose.String(), err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ACTION_USED)
	}
}

// Nor for Flurry of Blows.
func TestAWeaponCantripIsNoAttackActionForFlurryOfBlows(t *testing.T) {
	t.Parallel()
	monk := weaponHero{classes: []*charactersv1.ClassLevel{{ClassKey: "class:monk", Level: 4}, {ClassKey: "class:wizard", Level: 1}}, weapons: []string{"equipment:dagger"}}
	a, e := weaponDuel(t, monk, 1)
	a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(2))
	if o := actionOption(a.mustOptions(t, a.caio, e, "Toren"), flurry); o.GetEnabled() || o.GetReason().GetCode() != rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_ATTACK_ACTION_FIRST {
		t.Errorf("Flurry of Blows after the cantrip = %v, want ATTACK_ACTION_FIRST", o)
	}
	_, err := a.action(t, a.caio, e, "Toren", flurry)
	wantBlockedBy(t, "Flurry of Blows", err, blockedAttackFirst)
}

// CastSpell of a cantrip the sheet has by a grant answers the same way, naming the grant or not, and spends
// nothing.
func TestCastSpellDoesNotCastAGrantedWeaponCantrip(t *testing.T) {
	t.Parallel()
	elf := plainWizard(5)
	elf.classes, elf.highElf = []*charactersv1.ClassLevel{{ClassKey: "class:fighter", Level: 5}}, true
	a, e := weaponDuel(t, elf, 1)
	for _, grantedBy := range []string{"", "trait:high-elf-cantrip"} {
		_, err := a.cast(t, a.caio, e, "Toren", emberKey, nil, nil, func(r *playv1.CastSpellRequest) { r.GrantedBy = grantedBy })
		if connect.CodeOf(err) != connect.CodeInvalidArgument || !strings.Contains(err.Error(), "use RollAttack") {
			t.Errorf("CastSpell() granted by %q: error = %v, want invalid_argument: use RollAttack", grantedBy, err)
		}
	}
	a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15))
}
