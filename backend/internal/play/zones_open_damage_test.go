package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A damage that waits for its roll (#1624, #948): the one a zone with no saving throw opens, and the one a readied
// attack leaves off its turn. Whoever rolls it may do it at once, on anyone's turn, and the line of the zone's meeting
// waits with it. These tests need the database (MEURPG_TEST_DATABASE_URL). In the cave, Toren (the druid of spikeCave,
// Caio's) puts the spikes on columns 10 to 18; the goblin, placed at (18,7), walks to (15,7): three squares, 6d4.

// goblinInTheSpikes has Toren cast the spikes and puts the goblin, on its own turn, inside them.
func (c *cave) goblinInTheSpikes(t *testing.T) *playv1.Encounter {
	t.Helper()
	c.castSpikes(t, 14, 7)
	c.passTo(t, c.get(t, c.master), "Goblin")
	c.mustMove(t, c.master, "Goblin", 18, 7) // a placement: it travels nowhere
	return c.get(t, c.master)
}

// walkGoblin walks the goblin three squares through the spikes, on its turn.
func (c *cave) walkGoblin(t *testing.T) {
	t.Helper()
	if _, err := c.move(t, c.master, "Goblin", 15, 7); err != nil {
		t.Fatalf("MoveCombatant(Goblin through the spikes) error = %v", err)
	}
}

// pensantusWalks has Pensantus, a player's character, walk two squares inside the spikes on his own turn: 4d4.
func (c *cave) pensantusWalks(t *testing.T) *playv1.Encounter {
	t.Helper()
	c.castSpikes(t, 14, 7)
	c.passTo(t, c.get(t, c.master), "Pensantus")
	if _, err := c.move(t, c.ana, "Pensantus", 14, 7); err != nil {
		t.Fatalf("MoveCombatant(Pensantus through the spikes) error = %v", err)
	}
	return c.get(t, c.master)
}

// openSpikes is the only damage u reads waiting on the caster's options.
func (c *cave) openSpikes(t *testing.T, u *user, caster string) *playv1.PendingDamage {
	t.Helper()
	got := c.mustOptions(t, u, c.get(t, c.master), caster).GetPendingDamages()
	if len(got) != 1 {
		t.Fatalf("%s reads the damages %v of %s, want one", u.id, got, caster)
	}
	return got[0]
}

// spikeLines are the DAMAGE lines of the spikes u reads.
func (c *cave) spikeLines(t *testing.T, u *user) []*playv1.CombatLogEffect {
	t.Helper()
	var out []*playv1.CombatLogEffect
	for _, en := range c.zoneLines(t, u, spikeGrowthKey) {
		if en.GetEffect().GetChange() == playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_DAMAGE {
			out = append(out, en.GetEffect())
		}
	}
	return out
}

// wantSpikeLine checks that each reader has exactly one DAMAGE line, waiting or with the amount.
func (c *cave) wantSpikeLine(t *testing.T, step string, awaits bool, amount int32, readers ...*user) {
	t.Helper()
	for _, u := range readers {
		lines := c.spikeLines(t, u)
		if len(lines) != 1 {
			t.Errorf("%s: %s reads %d damage lines, want 1: %v", step, u.id, len(lines), lines)
			continue
		}
		if l := lines[0]; l.GetAwaitsRoll() != awaits || l.GetAmount() != amount {
			t.Errorf("%s: %s reads awaits_roll %v and amount %d, want %v and %d", step, u.id, l.GetAwaitsRoll(), l.GetAmount(), awaits, amount)
		}
	}
}

func TestTheCastersPlayerRollsAZonesDamageOffTurn(t *testing.T) {
	t.Parallel()
	c := spikeCave(t)
	e := c.goblinInTheSpikes(t)
	c.walkGoblin(t)
	p := c.openSpikes(t, c.caio, "Toren")
	if p.GetStatus() != playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_AWAITING_ROLL || p.GetDiceCount() != 6 || p.GetDiceSides() != 4 ||
		p.GetTargetId() != c.id(t, "Goblin") {
		t.Fatalf("the open damage = %v, want 6d4 on the goblin, to roll", p)
	}
	c.h.roller.queue(1, 1, 1, 1, 1, 1)
	if got := c.mustDamage(t, c.caio, e, p.GetId(), inAppDamage).GetPendingDamage().GetAmount(); got != 6 {
		t.Errorf("the amount rolled = %d, want 6", got)
	}
	if _, err := c.endTurn(t, c.master, e, false); err != nil {
		t.Errorf("EndTurn() of the goblin after the roll error = %v", err)
	}
}

func TestAZonesOpenDamageDoesNotHoldTheMoversTurn(t *testing.T) {
	t.Parallel()
	c := spikeCave(t)
	e := c.goblinInTheSpikes(t)
	c.walkGoblin(t)
	if _, err := c.endTurn(t, c.master, e, false); err != nil {
		t.Errorf("EndTurn() of the goblin with the damage open error = %v", err)
	}
	if got := c.spikeDamagesOf(t, "Goblin"); len(got) != 1 {
		t.Errorf("the damages after the turn = %v, want the one still open", got)
	}
}

func TestTheLineOfAZonesDamageWaitsForTheRoll(t *testing.T) {
	t.Parallel()
	c := spikeCave(t)
	e := c.goblinInTheSpikes(t)
	c.walkGoblin(t)
	readers := []*user{c.master, c.caio, c.ana}
	c.wantSpikeLine(t, "before the roll", true, 0, readers...)
	p := c.openSpikes(t, c.caio, "Toren")
	c.h.roller.queue(1, 1, 1, 1, 1, 1)
	c.mustDamage(t, c.caio, e, p.GetId(), inAppDamage)
	c.wantSpikeLine(t, "after the roll", false, 6, readers...)
}

// A player's character's damage waits for the master, who may apply another amount: the line reads what an attack's line
// gives (the rolled amount while it waits, the applied one after).
func TestTheLineOfAZonesDamageOnACharacter(t *testing.T) {
	t.Parallel()
	c := spikeCave(t)
	e := c.pensantusWalks(t)
	readers := []*user{c.master, c.caio, c.ana, c.bia}
	c.wantSpikeLine(t, "before the roll", true, 0, readers...)
	p := c.openSpikes(t, c.caio, "Toren")
	c.h.roller.queue(3, 3, 3, 3)
	c.mustDamage(t, c.caio, e, p.GetId(), inAppDamage)
	c.wantSpikeLine(t, "rolled, waiting for the master", false, 12, readers...)
	if _, err := c.master.combat.ApplyPendingDamage(t.Context(), connect.NewRequest(&playv1.ApplyPendingDamageRequest{
		CampaignId: c.campaignID, EncounterId: e.GetId(), PendingDamageId: p.GetId(), IdempotencyKey: newKey(), Amount: new(int32(5)),
	})); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	c.wantSpikeLine(t, "applied with another amount", false, 5, readers...)
}

// wantWalkUndone checks that the goblin is back where it started and nothing of the spikes is left.
func (c *cave) wantWalkUndone(t *testing.T) {
	t.Helper()
	if g := c.who(t, c.master, "Goblin"); g.GetCol() != 18 || g.GetRow() != 7 {
		t.Errorf("the goblin stands on (%d,%d), want (18,7)", g.GetCol(), g.GetRow())
	}
	if got := c.spikeDamagesOf(t, "Goblin"); len(got) != 0 {
		t.Errorf("the damages of the goblin = %v, want none", got)
	}
	if got := c.mustOptions(t, c.caio, c.get(t, c.master), "Toren").GetPendingDamages(); len(got) != 0 {
		t.Errorf("Caio still reads the damages %v", got)
	}
	for _, u := range []*user{c.master, c.caio, c.ana} {
		if lines := c.spikeLines(t, u); len(lines) != 0 {
			t.Errorf("%s still reads the lines %v", u.id, lines)
		}
	}
}

func TestUndoOfAWalkTakesTheZonesOpenDamage(t *testing.T) {
	t.Parallel()
	c := spikeCave(t)
	c.goblinInTheSpikes(t)
	c.walkGoblin(t)
	c.undoLast(t)
	c.wantWalkUndone(t)
}

func TestUndoOfAZonesRolledDamageThenOfTheWalk(t *testing.T) {
	t.Parallel()
	c := spikeCave(t)
	e := c.goblinInTheSpikes(t)
	c.walkGoblin(t)
	p := c.openSpikes(t, c.caio, "Toren")
	c.h.roller.queue(1, 1, 1, 1, 1, 1)
	c.mustDamage(t, c.caio, e, p.GetId(), inAppDamage)

	c.undoLast(t) // the roll
	c.wantSpikeLine(t, "the roll undone", true, 0, c.master, c.caio, c.ana)
	if got := c.spikeDamagesOf(t, "Goblin"); len(got) != 1 || got[0] != 6 {
		t.Errorf("the damages after the roll is undone = %v, want the 6d4 again", got)
	}
	c.undoLast(t) // the walk
	c.wantWalkUndone(t)
}

// wantNothingOfTheDamage checks that the player reads nothing of a damage: no line, no damage to roll, no wait.
func (c *cave) wantNothingOfTheDamage(t *testing.T, step string) {
	t.Helper()
	for _, u := range []*user{c.caio, c.ana} {
		if lines := c.spikeLines(t, u); len(lines) != 0 {
			t.Errorf("%s: %s reads the lines %v", step, u.id, lines)
		}
		if w := c.get(t, u).GetReactionWait(); w != nil {
			t.Errorf("%s: %s reads the wait %v", step, u.id, w)
		}
	}
	if got := c.mustOptions(t, c.caio, c.get(t, c.master), "Toren").GetPendingDamages(); len(got) != 0 {
		t.Errorf("%s: Caio reads the damages %v", step, got)
	}
}

func TestAHiddenCreaturesZoneDamageTellsThePlayersNothing(t *testing.T) {
	t.Parallel()
	c := spikeCave(t)
	e := c.goblinInTheSpikes(t)
	if _, err := c.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
		CampaignId: c.campaignID, EncounterId: e.GetId(), CombatantId: c.id(t, "Goblin"), IdempotencyKey: newKey(), Hidden: true,
	})); err != nil {
		t.Fatalf("SetCombatantHidden() error = %v", err)
	}
	c.walkGoblin(t)
	c.wantNothingOfTheDamage(t, "waiting")
	c.wantSpikeLine(t, "waiting", true, 0, c.master)
	p := c.openSpikes(t, c.master, "Toren")
	c.h.roller.queue(1, 1, 1, 1, 1, 1)
	c.mustDamage(t, c.master, e, p.GetId(), inAppDamage)
	c.wantNothingOfTheDamage(t, "rolled")
}

const darkDruid = "Druida Sombrio"

// npcSpikes has the master's druid cast the spikes and the goblin walk through them on its turn.
func (c *cave) npcSpikes(t *testing.T) *playv1.Encounter {
	t.Helper()
	res, err := c.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: c.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: darkDruid,
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: abilities(10, 12, 12, 16, 10), RaceKey: "race:human",
			Classes: []*charactersv1.ClassLevel{classLevel("class:druid", 5, "")}, PreparedSpellKeys: []string{spikeGrowthKey},
		}}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(%s) error = %v", darkDruid, err)
	}
	c.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: res.Msg.GetCharacter().GetId()}, {CharacterId: c.goblins.GetId()}},
		npcRolls: []int{2, 2},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 5},
		reveal:   []string{darkDruid, "Goblin"},
		at:       map[string][2]int32{"Toren": {5, 7}, "Pensantus": {3, 7}, "Brisa": {2, 7}, darkDruid: {22, 7}, "Goblin": {20, 7}},
	})
	c.passTo(t, c.get(t, c.master), darkDruid)
	c.mustCastArea(t, c.master, darkDruid, spikeGrowthKey, slotOfLevel(2), at(14, 7), nil)
	c.passTo(t, c.get(t, c.master), "Goblin")
	c.mustMove(t, c.master, "Goblin", 18, 7)
	c.walkGoblin(t)
	return c.get(t, c.master)
}

func TestTheMasterRollsTheDamageOfHisCastersZoneOffTurn(t *testing.T) {
	t.Parallel()
	c := spikeCave(t)
	e := c.npcSpikes(t)
	c.wantSpikeLine(t, "before the roll", true, 0, c.master, c.ana)
	p := c.openSpikes(t, c.master, darkDruid)
	if got := c.mustOptions(t, c.caio, e, "Toren").GetPendingDamages(); len(got) != 0 {
		t.Errorf("Caio reads the NPC caster's damages %v", got)
	}
	_, err := c.damage(t, c.caio, e, p.GetId(), inAppDamage)
	wantCode(t, "a player's roll of the NPC's damage", err, connect.CodePermissionDenied)
	c.h.roller.queue(1, 1, 1, 1, 1, 1)
	c.mustDamage(t, c.master, e, p.GetId(), inAppDamage)
	c.wantSpikeLine(t, "after the roll", false, 6, c.master, c.ana)
}

// A readied attack, weapon or spell, that hits off its turn (#948): the readier's player reads the damage at once and
// rolls it, or the master does, and it holds nobody else's turn.
func TestAReadiedHitsDamageIsRolledOffTurn(t *testing.T) {
	t.Parallel()
	weapon := func(t *testing.T) (*armed, *playv1.Encounter, *user, string) {
		a := newArmed(t)
		e := a.readyThenPass(t, nil)
		a.mustAnswer(t, a.caio, e, a.mustFire(t, e, "Toren").GetId(), useTyped(18))
		return a, e, a.caio, "Toren"
	}
	spell := func(t *testing.T) (*armed, *playv1.Encounter, *user, string) {
		a := newCasters(t)
		e := a.readyForRelease(t, fireBolt, 0, "Goblin")
		w := a.mustFire(t, e, "Pensantus")
		a.h.roller.queue(19)
		a.mustAnswer(t, a.ana, e, w.GetId(), useSpellAnswer)
		return a, e, a.ana, "Pensantus"
	}
	for _, c := range []struct {
		name     string
		hit      func(t *testing.T) (*armed, *playv1.Encounter, *user, string)
		byMaster bool
	}{
		{"weapon, the player rolls", weapon, false},
		{"weapon, the master rolls", weapon, true},
		{"spell attack, the player rolls", spell, false},
		{"spell attack, the master rolls", spell, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			a, e, player, readier := c.hit(t)
			by := player
			if c.byMaster {
				by = a.master
			}
			a.wantRolledOffTurn(t, e, player, by, readier)
		})
	}
}

// wantRolledOffTurn checks that the player finds the readier's one damage to roll, that another's turn passes with it open, and
// that by's roll lands it and leaves nothing.
func (a *armed) wantRolledOffTurn(t *testing.T, e *playv1.Encounter, player, by *user, readier string) {
	t.Helper()
	got := a.mustOptions(t, player, e, readier).GetPendingDamages()
	if len(got) != 1 || got[0].GetStatus() != playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_AWAITING_ROLL {
		t.Fatalf("the player's damages = %v, want one to roll", got)
	}
	if _, err := a.endTurn(t, a.master, e, false); err != nil {
		t.Fatalf("EndTurn() of another's turn with the damage open error = %v", err)
	}
	a.h.roller.queue(1)
	rolled := a.mustDamage(t, by, e, got[0].GetId(), inAppDamage).GetPendingDamage()
	if rolled.GetStatus() != playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_APPLIED {
		t.Errorf("the damage on the goblin = %v, want it applied with the roll", rolled)
	}
	if left := a.mustOptions(t, player, e, readier).GetPendingDamages(); len(left) != 0 {
		t.Errorf("the player still reads %v", left)
	}
}
