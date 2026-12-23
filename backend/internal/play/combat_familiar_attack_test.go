package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The familiar of a warlock with the Pact of the Chain attacks only when its warlock, on the warlock's own turn, gives up one
// attack of the Attack action (SRD 5.1, "Pact of the Chain"): the call is RollAttack as a reaction, which spends the familiar's
// reaction and the warlock's attack. These tests need the database (MEURPG_TEST_DATABASE_URL).

const eldritchBlast = "spell:eldritch-blast"

// chainSetup is what changes between the tables: the warlock's classes and weapons, where she stands, and the mode.
type chainSetup struct {
	classes []*charactersv1.ClassLevel
	choices []string
	weapons []string
	warlock [2]int32
	theatre bool
}

// loneWarlock has one attack in the Attack action, and stands next to the goblin.
func loneWarlock() chainSetup {
	return chainSetup{
		classes: []*charactersv1.ClassLevel{classLevel("class:warlock", 3, "")},
		weapons: []string{dagger, "equipment:handaxe"},
		warlock: [2]int32{4, 4},
	}
}

// twoAttackWarlock is a warlock with the two attacks of a fighter's Extra Attack.
func twoAttackWarlock() chainSetup {
	s := loneWarlock()
	s.classes = []*charactersv1.ClassLevel{classLevel("class:fighter", 5, ""), classLevel("class:warlock", 3, "")}
	s.choices = []string{"feature:fighter-fighting-style-defense"}
	return s
}

// chainTable is a fight where Brisa, a warlock with the Pact of the Chain, is on turn, and her imp Fagulha is next to the goblin.
type chainTable struct {
	*armed
	e   *playv1.Encounter
	key string // the imp's first attack
}

func newChainTable(t *testing.T, s chainSetup) *chainTable {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.bri = a.bia.heroSheet(t, a.campaignID, "Brisa", &charactersv1.FullSheet{
			BaseScores: abilities(14, 14, 14, 10, 16), RaceKey: "race:human", Classes: s.classes, WeaponKeys: s.weapons,
			CantripKeys: []string{eldritchBlast}, FeatureChoiceKeys: append([]string{"feature:pact-of-the-chain"}, s.choices...),
		})
	})
	a.mustCastSummon(t, a.bia, a.bri, findFamiliar, nil, 0, []string{"monster:imp"}, "Fagulha")
	p := plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{3},
		players:  map[string]int32{"Brisa": 20, "Toren": 12, "Fagulha": 2},
		reveal:   []string{"Goblin"},
		theatre:  s.theatre,
	}
	if !s.theatre {
		p.at = map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Brisa": s.warlock, "Fagulha": {5, 3}}
	}
	c := &chainTable{armed: a, e: a.start(t, p)}
	c.e = a.passTo(t, c.e, "Brisa")
	c.key = a.mustOptions(t, a.bia, c.e, "Fagulha").GetOptions().GetAttacks()[0].GetAttack().GetKey()
	return c
}

// familiar is the imp's attack on the goblin, as u.
func (c *chainTable) familiar(t *testing.T, u *user, face int32) (*playv1.RollAttackResponse, error) {
	t.Helper()
	return c.attackAs(t, u, c.e, "Fagulha", c.key, "Goblin", d20(face), true)
}

func (c *chainTable) mustFamiliar(t *testing.T, face int32) *playv1.RollAttackResponse {
	t.Helper()
	res, err := c.familiar(t, c.bia, face)
	if err != nil {
		t.Fatalf("the familiar's attack error = %v", err)
	}
	return res
}

// warlockAttacks is Brisa's dagger on the goblin, a miss.
func (c *chainTable) warlockAttacks(t *testing.T) (*playv1.RollAttackResponse, error) {
	t.Helper()
	return c.attack(t, c.bia, c.e, "Brisa", dagger, "Goblin", d20(1))
}

// attackLines is how many attacks the combat log has.
func (c *chainTable) attackLines(t *testing.T) int {
	t.Helper()
	n := 0
	for _, r := range c.log(t, c.master, c.e).GetRounds() {
		for _, en := range r.GetEntries() {
			if en.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_ATTACK {
				n++
			}
		}
	}
	return n
}

// spent is what the warlock and the imp have spent.
type spent struct {
	action    bool
	attacks   int
	bonus     bool
	reaction  bool // the imp's
	logged    int
	impAction bool
}

func (c *chainTable) wantSpent(t *testing.T, when string, want spent) {
	t.Helper()
	e := c.get(t, c.master)
	brisa, imp := byLabel(t, e, "Brisa"), byLabel(t, e, "Fagulha")
	got := spent{
		action: brisa.GetActionUsed(), attacks: c.attacksMade(t, "Brisa"), bonus: brisa.GetBonusActionUsed(),
		reaction: imp.GetReactionUsed(), logged: c.attackLines(t), impAction: imp.GetActionUsed(),
	}
	if got != want {
		t.Errorf("%s: spent = %+v, want %+v", when, got, want)
	}
}

func TestPactFamiliarIsRefusedOffItsWarlocksTurn(t *testing.T) {
	t.Parallel()
	for _, on := range []string{"Toren", "Goblin"} {
		t.Run(on, func(t *testing.T) {
			t.Parallel()
			c := newChainTable(t, loneWarlock())
			c.e = c.passTo(t, c.e, on)
			_, err := c.familiar(t, c.bia, 15)
			wantBlockedBy(t, "the familiar's attack on another's turn", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_FAMILIAR_NOT_OWNER_TURN)
			c.wantSpent(t, "after the refusal", spent{})
		})
	}
}

func TestPactFamiliarTakesTheWarlocksAttackAction(t *testing.T) {
	t.Parallel()
	c := newChainTable(t, loneWarlock())
	res := c.mustFamiliar(t, 15)
	if res.GetRoll().GetOutcome() != playv1.AttackOutcome_ATTACK_OUTCOME_HIT {
		t.Errorf("the familiar's attack = %v, want a hit", res.GetRoll())
	}
	after := spent{action: true, attacks: 1, reaction: true, logged: 1}
	c.wantSpent(t, "after the familiar's attack", after)

	_, err := c.familiar(t, c.bia, 15)
	wantBlockedBy(t, "a second attack of the familiar", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_REACTION_USED)
	_, err = c.warlockAttacks(t)
	wantBlockedBy(t, "the warlock's attack after giving up her only one", err, blockedActionUsed)
	c.wantSpent(t, "after the refusals", after)
}

func TestPactFamiliarTakesOneOfTwoAttacks(t *testing.T) {
	t.Parallel()
	c := newChainTable(t, twoAttackWarlock())
	c.mustFamiliar(t, 1)
	c.wantSpent(t, "after the familiar's attack", spent{action: true, attacks: 1, reaction: true, logged: 1})
	_, err := c.familiar(t, c.bia, 1)
	wantBlockedBy(t, "a second attack of the familiar", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_REACTION_USED)
	if _, err := c.warlockAttacks(t); err != nil {
		t.Fatalf("the warlock's other attack error = %v", err)
	}
	after := spent{action: true, attacks: 2, reaction: true, logged: 2}
	c.wantSpent(t, "after the warlock's attack", after)
	_, err = c.warlockAttacks(t)
	wantCode(t, "a third attack", err, connect.CodeFailedPrecondition)
	c.wantSpent(t, "after the third", after)
}

func TestPactFamiliarTakesTheSecondOfTwoAttacksAndUndoGivesItBack(t *testing.T) {
	t.Parallel()
	c := newChainTable(t, twoAttackWarlock())
	if _, err := c.warlockAttacks(t); err != nil {
		t.Fatalf("the warlock's first attack error = %v", err)
	}
	c.mustFamiliar(t, 1)
	c.wantSpent(t, "after both", spent{action: true, attacks: 2, reaction: true, logged: 2})
	c.undoLast(t, c.e)
	c.wantSpent(t, "after the undo", spent{action: true, attacks: 1, logged: 1})
	if _, err := c.warlockAttacks(t); err != nil {
		t.Errorf("the attack given back to the warlock error = %v", err)
	}
}

func TestPactFamiliarIsRefusedOnceTheActionWentElsewhere(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		use     func(t *testing.T, c *chainTable)
		attacks int
		logged  int
	}{
		"a cantrip": {attacks: 0, logged: 1, use: func(t *testing.T, c *chainTable) {
			t.Helper()
			if _, err := c.attack(t, c.bia, c.e, "Brisa", eldritchBlast, "Goblin", d20(1)); err != nil {
				t.Fatalf("Eldritch Blast error = %v", err)
			}
		}},
		"Dash": {use: func(t *testing.T, c *chainTable) {
			t.Helper()
			if _, err := c.action(t, c.bia, c.e, "Brisa", "standard:dash"); err != nil {
				t.Fatalf("Dash error = %v", err)
			}
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := loneWarlock()
			s.warlock = [2]int32{8, 8} // away from the goblin, so the cantrip rolls one die
			c := newChainTable(t, s)
			tc.use(t, c)
			_, err := c.familiar(t, c.bia, 15)
			wantBlockedBy(t, "the familiar's attack after "+name, err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_FAMILIAR_NO_ATTACK_LEFT)
			c.wantSpent(t, "after the refusal", spent{action: true, attacks: tc.attacks, logged: tc.logged})
		})
	}
}

// The goblin walks out of the reach of all three: Toren is offered an opportunity attack and the familiar is not.
func TestPactFamiliarHasNoOpportunityAttackOnAMap(t *testing.T) {
	t.Parallel()
	c := newChainTable(t, loneWarlock())
	c.e = c.passTo(t, c.e, "Goblin")
	if _, err := c.master.combat.MoveCombatant(t.Context(), connect.NewRequest(&playv1.MoveCombatantRequest{
		CampaignId: c.campaignID, EncounterId: c.e.GetId(), CombatantId: c.id(t, "Goblin"), IdempotencyKey: newKey(), Col: 4, Row: 0,
	})); err != nil {
		t.Fatalf("MoveCombatant(Goblin) error = %v", err)
	}
	reactors := c.offeredReactors(t)
	if !slices.Contains(reactors, "Toren") || slices.Contains(reactors, "Fagulha") {
		t.Errorf("offered reactors = %v, want Toren among them and not Fagulha", reactors)
	}
}

func TestPactFamiliarCannotBeOfferedAnOpportunityAttackWithoutAMap(t *testing.T) {
	t.Parallel()
	s := loneWarlock()
	s.theatre = true
	c := newChainTable(t, s)
	c.e = c.passTo(t, c.e, "Goblin")
	c.mustOffer(t, c.e, "Goblin", "Toren")
	_, err := c.offer(t, c.master, c.e, "Goblin", "Fagulha")
	wantCode(t, "OfferOpportunity to the familiar", err, connect.CodeFailedPrecondition)
	if got := c.offeredReactors(t); !slices.Equal(got, []string{"Toren"}) {
		t.Errorf("offered reactors = %v, want Toren alone", got)
	}
}

func (c *chainTable) offeredReactors(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, o := range c.get(t, c.master).GetOpportunityOffers() {
		out = append(out, o.GetReactorLabel())
	}
	return out
}

func TestPactFamiliarCannotReadyAnAttack(t *testing.T) {
	t.Parallel()
	c := newChainTable(t, loneWarlock())
	c.e = c.passTo(t, c.e, "Fagulha")
	for who, u := range map[string]*user{"its player": c.bia, "the master": c.master} {
		_, err := c.ready(t, u, &playv1.ReadyActionRequest{
			CampaignId: c.campaignID, EncounterId: c.e.GetId(), CombatantId: c.id(t, "Fagulha"), IdempotencyKey: newKey(),
			TriggerText: readyTrigger, Kind: playv1.ReadiedKind_READIED_KIND_ATTACK, ActionKey: c.key, TargetCombatantId: c.id(t, "Goblin"),
		})
		wantCode(t, "a readied attack of the familiar, by "+who, err, connect.CodeFailedPrecondition)
	}
	if got := c.readiedStatus(t, "Fagulha"); got != "" {
		t.Errorf("the familiar's readied actions = %q, want none", got)
	}
	if byLabel(t, c.get(t, c.master), "Fagulha").GetActionUsed() {
		t.Error("a refused readied attack spent the familiar's action")
	}
}

func TestPactFamiliarHoldsTheMasterToTheRule(t *testing.T) {
	t.Parallel()
	c := newChainTable(t, loneWarlock())
	c.e = c.passTo(t, c.e, "Goblin")
	_, err := c.familiar(t, c.master, 15)
	wantBlockedBy(t, "the master off the warlock's turn", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_FAMILIAR_NOT_OWNER_TURN)
	c.wantSpent(t, "after the refusal off turn", spent{})

	c.e = c.passTo(t, c.e, "Brisa")
	if _, err := c.action(t, c.bia, c.e, "Brisa", "standard:dash"); err != nil {
		t.Fatalf("Dash error = %v", err)
	}
	_, err = c.familiar(t, c.master, 15)
	wantBlockedBy(t, "the master after the warlock's Dash", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_FAMILIAR_NO_ATTACK_LEFT)
	c.wantSpent(t, "after the refusal", spent{action: true})
}

func TestPactFamiliarAttackUndoGivesBothBack(t *testing.T) {
	t.Parallel()
	c := newChainTable(t, loneWarlock())
	c.mustFamiliar(t, 15)
	c.wantSpent(t, "after the familiar's attack", spent{action: true, attacks: 1, reaction: true, logged: 1})
	c.undoLast(t, c.e)
	c.wantSpent(t, "after the undo", spent{})
	if left := c.attacksLeft(t, c.e, "Brisa"); left != 1 {
		t.Errorf("the warlock's attacks left after the undo = %d, want 1", left)
	}
	c.mustFamiliar(t, 1)
	c.wantSpent(t, "after attacking again", spent{action: true, attacks: 1, reaction: true, logged: 1})
}

// Two light weapons would give a second attack with the bonus action after a weapon attack; the familiar's attack is none.
func TestPactFamiliarAttackOpensNoSecondWeaponAttack(t *testing.T) {
	t.Parallel()
	c := newChainTable(t, loneWarlock())
	c.mustFamiliar(t, 1)
	opts := c.mustOptions(t, c.bia, c.e, "Brisa")
	for _, key := range []string{dagger, "equipment:handaxe"} {
		if o := attackOption(opts, key); o == nil || o.GetEnabled() {
			t.Errorf("the option of %s = %v, want it listed and disabled", key, o)
		}
		_, err := c.attack(t, c.bia, c.e, "Brisa", key, "Goblin", d20(1))
		wantCode(t, "a weapon attack of the warlock, "+key, err, connect.CodeFailedPrecondition)
	}
	c.wantSpent(t, "after the refusals", spent{action: true, attacks: 1, reaction: true, logged: 1})
}

// The familiar's line names its warlock as who gave up the attack, and calls it no opportunity attack.
func TestPactFamiliarAttackNamesTheWarlockInTheLog(t *testing.T) {
	t.Parallel()
	c := newChainTable(t, loneWarlock())
	c.mustFamiliar(t, 1)
	for who, u := range map[string]*user{"the master": c.master, "the warlock's player": c.bia} {
		lines := logLinesOf(t, c.armed, u, c.e, playv1.CombatLogKind_COMBAT_LOG_KIND_ATTACK)
		if len(lines) != 1 {
			t.Fatalf("%s reads %d attack lines, want 1", who, len(lines))
		}
		line := lines[0]
		if line.GetAttackGivenUpBy() != "Brisa" || line.GetAsReaction() {
			t.Errorf("%s reads given up by %q, as reaction %v, want Brisa and false", who, line.GetAttackGivenUpBy(), line.GetAsReaction())
		}
	}
}

// The familiar's attacks are enabled exactly while its warlock can give one up, and else say why.
func TestPactFamiliarOptionsFollowTheWarlock(t *testing.T) {
	t.Parallel()
	c := newChainTable(t, loneWarlock())
	want := func(when string, code rulesv1.DisabledReasonCode) {
		t.Helper()
		o := c.mustOptions(t, c.bia, c.e, "Fagulha").GetOptions().GetAttacks()[0]
		if o.GetEnabled() != (code == rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_UNSPECIFIED) || o.GetReason().GetCode() != code {
			t.Errorf("%s: the familiar's attack = %v %v, want %v", when, o.GetEnabled(), o.GetReason(), code)
		}
	}
	want("on the warlock's turn", rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_UNSPECIFIED)
	if _, err := c.warlockAttacks(t); err != nil {
		t.Fatalf("the warlock's attack error = %v", err)
	}
	want("after the warlock's one attack", rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_FAMILIAR_NO_ATTACK_LEFT)
	c.e = c.passTo(t, c.e, "Goblin")
	want("on another's turn", rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_FAMILIAR_NOT_OWNER_TURN)
}
