package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// #1260: the master's creatures past their action economy are warned, and a legal routine is not. These tests need the
// database (MEURPG_TEST_DATABASE_URL).

const (
	mummyGlare = "monster:mummy#dreadful-glare"
	frightful  = "monster:adult-red-dragon#frightful-presence"
	claw       = "basic:1"
)

// wantAttackWarned is a warned RollAttack by the master.
func (a *armed) wantAttackWarned(t *testing.T, e *playv1.Encounter, actor, key, target string, asReaction bool) {
	t.Helper()
	a.wantWarnedUnspent(t, actor, "an attack the economy does not give", func() error {
		_, err := a.attackAs(t, a.master, e, actor, key, target, d20(1), asReaction)
		return err
	})
}

func (a *armed) spendReaction(t *testing.T, label string) {
	t.Helper()
	a.execSQL(t, `UPDATE combatants SET reaction_used = true WHERE id = $1`, a.id(t, label))
}

func TestIssue1260_ASecondAttackOfACreatureWithNoMultiattackIsWarned(t *testing.T) {
	t.Parallel()
	a, e := multiattackFight(t, "monster:goblin", "Batedor")
	a.mustAttack(t, a.master, e, "Batedor", sword, "Toren", d20(1))
	a.wantAttackWarned(t, e, "Batedor", sword, "Toren", false)
}

func TestIssue1260_ASecondSpellInTheTurnIsWarned(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.wizardFight(t, true, nil)
	a.mustCast(t, a.master, e, npcMage, magicMissileSpell, slotOfLevel(1), []*playv1.SpellTarget{darts(a, t, "Toren", 3)}, noCastRoll)
	a.wantWarnedUnspent(t, npcMage, "Burning Hands after Magic Missile", func() error {
		_, err := a.cast(t, a.master, e, npcMage, burningHands, slotOfLevel(1), a.at(t, "Toren"), noCastRoll)
		return err
	})
}

// orcAfterItsAttack is an orc on turn that has made its attack.
func orcAfterItsAttack(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a, e := multiattackFight(t, "monster:orc", "Saqueador")
	a.mustAttack(t, a.master, e, "Saqueador", sword, "Toren", d20(1))
	return a, e
}

func TestIssue1260_DashAfterTheAttackIsWarned(t *testing.T) {
	t.Parallel()
	a, e := orcAfterItsAttack(t)
	a.wantWarnedUnspent(t, "Saqueador", "Dash", func() error {
		_, err := a.action(t, a.master, e, "Saqueador", actionDash)
		return err
	})
}

func TestIssue1260_AGrappleAfterTheAttackIsWarned(t *testing.T) {
	t.Parallel()
	a, e := orcAfterItsAttack(t)
	x := &cx{armed: a, e: e}
	a.wantWarnedUnspent(t, "Saqueador", "a grapple", func() error {
		_, err := x.grapple(t, a.master, "Saqueador", "Toren", 10)
		return err
	})
}

func TestIssue1260_AReactionAttackWithTheReactionSpentIsWarned(t *testing.T) {
	t.Parallel()
	a, e := multiattackFight(t, "monster:bandit", "Salteador")
	e = a.passTo(t, e, "Toren")
	a.spendReaction(t, "Salteador")
	a.wantAttackWarned(t, e, "Salteador", sword, "Toren", true)
}

// spentReactorOffer is a theatre combat where Toren is on turn and the goblin's reaction can be spent.
func spentReactorOffer(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a, e := multiattackFight(t, "monster:goblin", "Batedor")
	return a, a.passTo(t, e, "Toren")
}

func TestIssue1260_AnOfferByHandForASpentReactionIsWarned(t *testing.T) {
	t.Parallel()
	a, e := spentReactorOffer(t)
	a.spendReaction(t, "Batedor")
	a.wantWarnedUnspent(t, "Batedor", "an offer to a creature with no reaction", func() error {
		_, err := a.offer(t, a.master, e, "Toren", "Batedor")
		return err
	})
}

func TestIssue1260_AnAnswerToAnOfferWithTheReactionSpentIsWarned(t *testing.T) {
	t.Parallel()
	a, e := spentReactorOffer(t)
	offer := a.mustOffer(t, e, "Toren", "Batedor")
	id := offer.GetEncounter().GetOpportunityOffers()[0].GetId()
	a.spendReaction(t, "Batedor")
	a.wantWarnedUnspent(t, "Batedor", "the answer to the offer", func() error {
		_, err := a.attackWithOffer(t, a.master, e, "Batedor", sword, "Toren", id, d20(1))
		return err
	})
}

func TestIssue1260_AnAnswerToAnOfferWithTheReactionFreeGoesWithNoWarning(t *testing.T) {
	t.Parallel()
	a, e := spentReactorOffer(t)
	id := a.mustOffer(t, e, "Toren", "Batedor").GetEncounter().GetOpportunityOffers()[0].GetId()
	if _, err := a.attackWithOffer(t, a.master, e, "Batedor", sword, "Toren", id, d20(1)); err != nil {
		t.Fatalf("the answer with the reaction free error = %v", err)
	}
}

// mummyAfterItsRoutine is a mummy that used its Dreadful Glare and then its fist.
func mummyAfterItsRoutine(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a, e := multiattackFight(t, "monster:mummy", "Guardião")
	a.h.roller.queue(20)
	a.mustUseAction(t, a.master, e, "Guardião", mummyGlare, []string{"Toren"})
	a.mustAttack(t, a.master, e, "Guardião", sword, "Toren", d20(1))
	return a, e
}

func TestIssue1260_ASecondGlareAfterTheRoutineIsWarned(t *testing.T) {
	t.Parallel()
	a, e := mummyAfterItsRoutine(t) // the routine itself warns about nothing
	a.wantWarnedUnspent(t, "Guardião", "a second Dreadful Glare", func() error {
		_, err := a.useAction(t, a.master, e, "Guardião", mummyGlare, []string{"Brisa"})
		return err
	})
}

// veteranRoutine is the veteran's Multiattack: two longsword attacks and one shortsword attack.
func veteranRoutine(t *testing.T, a *armed, e *playv1.Encounter) {
	t.Helper()
	for _, key := range []string{sword, sword, shortBow} { // basic:1 is the shortsword of this block
		a.mustAttack(t, a.master, e, "Mercenário", key, "Toren", d20(1))
	}
}

func TestIssue1260_AFourthAttackOfAVeteranIsWarned(t *testing.T) {
	t.Parallel()
	a, e := multiattackFight(t, "monster:veteran", "Mercenário")
	veteranRoutine(t, a, e)
	a.wantAttackWarned(t, e, "Mercenário", sword, "Toren", false)
}

func TestIssue1260_AVeteransThreeAttacksGoWithNoWarning(t *testing.T) {
	t.Parallel()
	a, e := multiattackFight(t, "monster:veteran", "Mercenário")
	veteranRoutine(t, a, e)
}

func TestIssue1260_ADragonsFrightfulPresenceThenBiteAndClawsGoWithNoWarning(t *testing.T) {
	t.Parallel()
	a, e, _ := dragonFight(t)
	a.h.roller.queue(20)
	a.mustUseAction(t, a.master, e, "Draco", frightful, []string{"Toren"})
	for _, key := range []string{dragonBite, claw, claw} {
		a.mustAttack(t, a.master, e, "Draco", key, "Toren", d20(1))
	}
}

func TestIssue1260_ALegendaryAttackOffTurnGoesWithNoWarning(t *testing.T) {
	t.Parallel()
	a, e := onToren(t)
	if _, err := a.legendaryAttack(t, e, "Draco", "tail-attack", dragonTail, "Toren", 1); err != nil {
		t.Fatalf("legendary attack error = %v", err)
	}
	if got := a.spentOn(t, "Draco"); got != 1 {
		t.Errorf("the dragon spent %d legendary actions, want 1", got)
	}
	if byLabel(t, a.get(t, a.master), "Draco").GetActionUsed() {
		t.Error("the legendary attack spent the dragon's action")
	}
}

func TestIssue1260_AnUndoneAttackGivesTheActionBackWithNoWarning(t *testing.T) {
	t.Parallel()
	a, e := multiattackFight(t, "monster:goblin", "Batedor")
	a.mustAttack(t, a.master, e, "Batedor", sword, "Toren", d20(1))
	(&cave{armed: a}).undoLast(t)
	a.mustAttack(t, a.master, e, "Batedor", sword, "Toren", d20(1))
}

func TestIssue1260_AGlareAfterTheFistGoesWithNoWarning(t *testing.T) {
	t.Parallel()
	a, e := multiattackFight(t, "monster:mummy", "Guardião")
	a.mustAttack(t, a.master, e, "Guardião", sword, "Toren", d20(1))
	a.h.roller.queue(20)
	a.mustUseAction(t, a.master, e, "Guardião", mummyGlare, []string{"Toren"})
}

// The master makes a legal two-weapon attack for Toren, who has no fighting style that adds the modifier.
func TestIssue1260_TheMastersOffHandAttackForAPlayerGoesWithNoWarning(t *testing.T) {
	t.Parallel()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.heroWith(t, a.campaignID, "Toren", classLevel("class:fighter", 1, ""), abilities(16, 13, 14, 10, 8), []string{shortsword, dagger}, nil,
			[]string{"feature:fighter-fighting-style-defense"})
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, abilities(10, 14, 12, 16, 8), nil, []string{fireBolt})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 1, abilities(10, 16, 14, 10, 8), []string{rapier}, nil)
	})
	e := a.closeFight(t)
	a.mustAttack(t, a.master, e, "Toren", shortsword, "Goblin", d20(1))
	p := wantHit(t, "off hand", a.mustAttack(t, a.master, e, "Toren", dagger, "Goblin", d20(15)), hit)
	if p.GetBonus() != 0 {
		t.Errorf("off hand damage bonus = %d, want none (no ability modifier)", p.GetBonus())
	}
}

// torenAfterItsAttack is Toren on turn with his one attack made by his player.
func torenAfterItsAttack(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmed(t)
	e := a.threeAndAGoblin(t)
	a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(1))
	return a, e
}

func TestIssue1260_TheMastersSecondAttackForAnAbsentPlayerIsWarned(t *testing.T) {
	t.Parallel()
	a, e := torenAfterItsAttack(t)
	a.wantAttackWarned(t, e, "Toren", battleaxe, "Goblin", false)
}

func TestIssue1260_APlayersSecondAttackIsStillRefused(t *testing.T) {
	t.Parallel()
	a, e := torenAfterItsAttack(t)
	_, err := a.attack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(1))
	wantBlockedBy(t, "a second attack", err, blockedActionUsed)
}

func TestIssue1260_TheMastersBonusFeatureWithTheBonusActionSpentIsWarned(t *testing.T) {
	t.Parallel()
	m := newFeatureTable(t)
	e := m.fight(t)
	m.h.roller.queue(3, 3)
	m.mustUse(t, m.master, e, "Pensantus", "Brado", m.validArgs(t, "Brado"))
	m.wantWarnedUnspent(t, "Pensantus", "a second Brado", func() error {
		_, err := m.use(t, m.master, e, "Pensantus", "Brado", m.validArgs(t, "Brado"))
		return err
	})
}

// twoScimitarFight is a goblin, with a scimitar in each of the two lines of its block, on turn without a map.
func twoScimitarFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmed(t)
	line := &charactersv1.BasicAttack{Name: "Cimitarra", AttackBonus: 4, DamageDiceCount: 1, DamageDiceSides: 6, DamageBonus: 2, DamageType: charactersv1.DamageType_DAMAGE_TYPE_SLASHING}
	res, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_MINION, Name: "Duelista",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Basic{Basic: &charactersv1.BasicSheet{
			HitPointsMax: 7, ArmorClass: 12, SpeedFt: 30, Attacks: []*charactersv1.BasicAttack{line, line},
		}}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(Duelista) error = %v", err)
	}
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: res.Msg.GetCharacter().GetId()}}, npcRolls: []int{20}, reveal: []string{"Duelista"},
		players: map[string]int32{"Toren": 10, "Pensantus": 5, "Brisa": 1}, theatre: true,
	})
	return a, e
}

func TestIssue1260_AnotherLineOfTheBlockIsNoFreeOffHandAttack(t *testing.T) {
	t.Parallel()
	a, e := twoScimitarFight(t)
	hit := a.mustAttack(t, a.master, e, "Duelista", sword, "Toren", d20(19))
	if got := a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), typedDamage(3)).GetPendingDamage().GetAmount(); got != 5 {
		t.Errorf("damage = %d, want 5 (the die and the line's modifier)", got)
	}
	a.wantAttackWarned(t, e, "Duelista", shortBow, "Toren", false) // the second line
}
