package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// sidedFight is a party of two and two enemies that alternate in the order of the fight.
func sidedFight() []playdb.Combatant {
	at := func(id, kind, side string) playdb.Combatant {
		return playdb.Combatant{ID: id, Label: id, Kind: kind, Side: side}
	}
	return []playdb.Combatant{
		at("p1", kindPlayer, "party"), at("g1", kindNPC, "enemy"), at("p2", kindPlayer, "party"), at("g2", kindNPC, "enemy"),
	}
}

func listedIDs(list []*playv1.TargetInReach) []string {
	var out []string
	for _, tg := range list {
		out = append(out, tg.GetCombatantId())
	}
	return out
}

func resourceIDs(list []*playv1.ResourceTarget) []string {
	var out []string
	for _, tg := range list {
		out = append(out, tg.GetTarget().GetCombatantId())
	}
	return out
}

func wantIDs(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// A dead ally comes before a dead enemy that stands earlier in the order: Revivify helps. No database.
func TestTheRevivifyListPutsTheCastersSideFirst(t *testing.T) {
	t.Parallel()
	cs := sidedFight()
	cs[1].Defeated, cs[2].Defeated = true, true // g1, then p2
	sc := revivifyScene{d: &encounterData{enc: playdb.Encounter{Mode: modeTheatre}, cs: cs}, v: combatViewer{master: true}, caster: cs[0]}
	res := &playv1.PreviewRevivifyResponse{}
	listRevivifyTargets(res, rules.ReviveSpec{WindowRounds: 10}, sc, sc.v)
	var got []string
	for _, tg := range res.GetTargets() {
		got = append(got, tg.GetTargetId())
	}
	wantIDs(t, "Revivify of p1", got, "p2", "g1")
}

// The order of a list follows what is being done (#2050): what attacks, asks a save or deals damage shows the other side of who
// acts first; everything else shows their own side first; each side in the order of the fight. An attack of a weapon or of a
// creature's action leaves the attacker out; a spell attack and a spell list the caster. No database.
func TestTargetListsPutTheSideOfWhatIsDoneFirst(t *testing.T) {
	t.Parallel()
	cs := sidedFight()
	p1, g1 := cs[0], cs[1]
	v := combatViewer{master: true}
	board := grid.Terrain{}
	theatre := playdb.Encounter{Mode: modeTheatre}
	weapon := targetScope{theatre: true}
	wantIDs(t, "a weapon of p1", listedIDs(targetsFor(board, cs, p1, v, 5, weapon)), "g1", "g2", "p2")
	wantIDs(t, "a weapon or an action of g1", listedIDs(targetsFor(board, cs, g1, v, 5, weapon)), "p1", "p2", "g2")
	wantIDs(t, "a spell attack of p1", listedIDs(targetsFor(board, cs, p1, v, 5, targetScope{theatre: true, ownCaster: true})), "g1", "g2", "p1", "p2")

	var contest []string
	for _, tg := range contestTargets(theatre, cs, p1, v, 5) {
		contest = append(contest, tg.GetCombatantId())
	}
	wantIDs(t, "a grapple of p1", contest, "g1", "g2", "p2")

	wantIDs(t, "Lay on Hands of p1", resourceIDs(layOnHandsTargets(board, cs, p1, v, true).GetTargets()), "p1", "p2", "g1", "g2")
	wantIDs(t, "Bardic Inspiration of p1", resourceIDs(bardicInspirationTargets(board, cs, p1, v, theatre).GetTargets()), "p2", "g1", "g2")

	scene := featureScene{enc: theatre, cs: cs, who: p1, v: v}
	wantIDs(t, "a helping feature of p1", resourceIDs(scene.candidates(link.FeatureUse{TargetWho: rules.FeatureWhoAlly})), "p1", "p2", "g1", "g2")
	wantIDs(t, "a feature against enemies", resourceIDs(scene.candidates(link.FeatureUse{TargetWho: rules.FeatureWhoEnemy})), "g1", "g2", "p1", "p2")

	if want := sidedFight(); !slices.EqualFunc(cs, want, func(a, b playdb.Combatant) bool { return a.ID == b.ID }) {
		t.Errorf("the lists changed the order of the fight: %v", cs)
	}
}

// A spell's list follows what the spell states: an attack roll, a saving throw or damage; a heal or none of those.
func TestSpellTargetListsPutTheSideOfWhatTheSpellDoesFirst(t *testing.T) {
	t.Parallel()
	cs := sidedFight()
	p1, g1 := cs[0], cs[1]
	v := combatViewer{master: true}
	for name, c := range map[string]struct {
		spell link.Spell
		harms bool
	}{
		"attack roll":   {link.Spell{AttackType: "ranged"}, true},
		"saving throw":  {link.Spell{SaveAbility: "dex"}, true},
		"damage":        {link.Spell{Damages: []link.Dice{{Count: 1, Sides: 4}}}, true},
		"heal":          {link.Spell{Heal: &link.Dice{Count: 1, Sides: 8}}, false},
		"none of those": {link.Spell{}, false},
	} {
		c.spell.Key, c.spell.RangeKind, c.spell.RangeFt = "spell:x", rules.RangeRanged, 30
		party, enemy := []string{"p1", "p2"}, []string{"g1", "g2"}
		ofP1, ofG1 := slices.Concat(party, enemy), slices.Concat(enemy, party)
		if c.harms {
			ofP1, ofG1 = ofG1, ofP1
		}
		wantIDs(t, name+" of p1", listedIDs(spellTargetList(grid.Terrain{}, cs, p1, v, c.spell, true)), ofP1...)
		wantIDs(t, name+" of g1", listedIDs(spellTargetList(grid.Terrain{}, cs, g1, v, c.spell, true)), ofG1...)
	}
}

// attackAndHealLists are the labels of the first attack's targets and of Cure Wounds' that u reads for the combatant.
func (a *armed) attackAndHealLists(t *testing.T, u *user, e *playv1.Encounter, label string) (attack, heal []string) {
	t.Helper()
	res := a.mustOptions(t, u, e, label)
	if len(res.GetAttackTargets()) == 0 {
		t.Fatalf("%s has no attack list", label)
	}
	for _, tg := range res.GetAttackTargets()[0].GetTargets() {
		attack = append(attack, tg.GetLabel())
	}
	for _, l := range res.GetSpellTargets() {
		if l.GetSpellKey() == cureWounds && len(heal) == 0 {
			for _, tg := range l.GetTargets() {
				heal = append(heal, tg.GetLabel())
			}
		}
	}
	return attack, heal
}

// wantBySide is what the lists of who must show, from the order of the fight: the attack's with the other side first and
// without who, the heal's with who's own side first and with who.
func (a *armed) wantBySide(t *testing.T, who string) (attack, heal []string) {
	t.Helper()
	e := a.get(t, a.master)
	side := byLabel(t, e, who).GetSide()
	var foes, own, ownAndWho []string
	for _, c := range e.GetCombatants() {
		switch {
		case c.GetSide() != side:
			foes = append(foes, c.GetLabel())
		case c.GetLabel() != who:
			own = append(own, c.GetLabel())
			fallthrough
		default:
			ownAndWho = append(ownAndWho, c.GetLabel())
		}
	}
	return slices.Concat(foes, own), slices.Concat(ownAndWho, foes)
}

// wantListsBySide checks the lists of the enemies' healer, read by the master, and of Sálvia, read by her player, each on
// its own turn (a spell is listed only for who can cast it now); the healer comes first in the order, and Sálvia is left on turn.
func (a *armed) wantListsBySide(t *testing.T, e *playv1.Encounter, when string) {
	t.Helper()
	for _, r := range []targetRead{{a.master, "Curandeiro"}, {a.bia, "Sálvia"}} {
		who, u := r.who, r.u
		a.passTo(t, e, who)
		attack, heal := a.attackAndHealLists(t, u, e, who)
		wantAttack, wantHeal := a.wantBySide(t, who)
		if !slices.Equal(attack, wantAttack) {
			t.Errorf("%s: the attack list of %s = %v, want %v", when, who, attack, wantAttack)
		}
		if !slices.Equal(heal, wantHeal) {
			t.Errorf("%s: the heal list of %s = %v, want %v", when, who, heal, wantHeal)
		}
	}
	if attack, _ := a.attackAndHealLists(t, a.bia, e, "Sálvia"); !slices.Equal(attack[:2], []string{"Curandeiro", "Goblin"}) {
		t.Errorf("%s: Sálvia's first rows = %v, want the enemies", when, attack[:2])
	}
}

// newSummoningHealers is a party whose druid summons and heals, and an enemy cleric who heals.
func newSummoningHealers(t *testing.T) (*armed, string) {
	t.Helper()
	var healer string
	a := newArmedWith(t, func(a *armed) {
		scores := &rulesv1.AbilityScores{Strength: 14, Dexterity: 12, Constitution: 14, Intelligence: 10, Wisdom: 16, Charisma: 8}
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, scores, []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 3, scores, nil, []string{fireBolt},
			[]string{magicMissileSpell}, []string{magicMissileSpell})
		a.bri = a.bia.caster(t, a.campaignID, "Sálvia", "class:druid", "race:human", 5, scores, nil, nil, nil,
			[]string{conjureAnimals, cureWounds})
		res, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
			CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: "Curandeiro",
			Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
				BaseScores: scores, RaceKey: "race:human", Classes: []*charactersv1.ClassLevel{{ClassKey: "class:cleric", Level: 3}},
				PreparedSpellKeys: []string{cureWounds}, WeaponKeys: []string{maceKey},
			}}},
		}))
		if err != nil {
			t.Fatalf("CreateCharacter(Curandeiro) error = %v", err)
		}
		healer = res.Msg.GetCharacter().GetId()
	})
	return a, healer
}

// A creature summoned between two rounds does not move an enemy's row in an attack's list, and a heal's list keeps each
// side together (#2050). It needs the database.
func TestIssue2050_TheTargetListsKeepTheSidesTogetherAcrossRounds(t *testing.T) {
	t.Parallel()
	a, healer := newSummoningHealers(t)
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: healer}, {CharacterId: a.goblin.GetId()}},
		npcRolls: []int{17, 1}, // the healer acts before Sálvia, so its first round is read before the summon
		players:  map[string]int32{"Pensantus": 20, "Sálvia": 15, "Toren": 12},
		reveal:   []string{"Curandeiro", "Goblin"},
		theatre:  true,
	})
	a.wantListsBySide(t, e, "round 1")
	if _, err := a.summonWolves(t, a.bia, e, 14); err != nil {
		t.Fatalf("Conjurar Animais error = %v", err)
	}
	a.passToNextRound(t)
	a.wantListsBySide(t, e, "round 2, after the summon")
}
