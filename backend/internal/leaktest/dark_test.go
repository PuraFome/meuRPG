package leaktest

import (
	"testing"

	"google.golang.org/protobuf/proto"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Who sees whom in the dark (RN-10): on a dark fog map a warlock with Devil's Sight attacks a creature with darkvision
// and one without it. The second cannot see her: she reads one "Outra fonte" more and the mode it gives, and nothing
// else differs; the master reads the source, and the other player and the table screen read neither creature's senses.

// darkRun is what each of the readers of one of the two fights gets.
type darkRun struct {
	offer  *playv1.TargetInReach // the wizard's spell on the creature, as its player reads the options
	cast   []*playv1.AdvantageSource
	master *playv1.TargetInReach
	weapon *playv1.RollAttackResponse // the wizard's weapon attack on the creature, as its player reads the answer
}

const acidArrow = "spell:acid-arrow"

// spellOffer is the target of the wizard's spell in the options, as p reads them.
func (z *zoneTable) spellOffer(p *person, target string) *playv1.TargetInReach {
	res := must(p.combat.GetTurnOptions(z.t.Context(), rq(&playv1.GetTurnOptionsRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.wizardC})))
	for _, l := range res.GetSpellTargets() {
		if l.GetSpellKey() != acidArrow {
			continue
		}
		for _, tg := range l.GetTargets() {
			if tg.GetCombatantId() == target {
				return tg
			}
		}
	}
	z.t.Fatalf("%s reads no %s on the creature: %v", p.name, acidArrow, res.GetSpellTargets())
	return nil
}

// darkCreature builds the dark fight with the creature of the key, beside nobody, and returns its combatant.
func darkCreature(t *testing.T, key string, hidden bool) (*zoneTable, string) {
	t.Helper()
	z := newZoneTableOf(t, nil, acidArrow)
	m := z.master
	must(m.maps.SetMapFog(t.Context(), rq(&mapsv1.SetMapFogRequest{CampaignId: z.campaign, MapId: z.fogMap, BaseLight: mapsv1.LightLevel_LIGHT_LEVEL_DARK.Enum()})))
	added := must(m.combat.AddMonsters(t.Context(), rq(&playv1.AddMonstersRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), IdempotencyKey: newKey(), CreatureKey: key, Count: 1, Hidden: &hidden, Name: z.secrets.public("vis-Vulto"),
	})))
	id := added.GetCombatantIds()[0]
	z.forceMove(id, wizardCol+3, wizardRow)
	return z, id
}

// quietDark checks that no reader besides the master gets a source of an attack or the creature's kind.
func (z *zoneTable) quietDark(t *testing.T, key string, readers ...*person) {
	t.Helper()
	needles := []string{"ADVANTAGE_SOURCE_KIND", "não vê", key}
	for _, p := range readers {
		requireClean(t, p.name, "the combat", jsonOf(must(p.combat.GetEncounter(t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: z.campaign})))), needles)
		requireClean(t, p.name, "the log", jsonOf(must(p.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()})))), needles)
	}
	requireClean(t, "the table screen", "the screen", jsonOf(must(z.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: z.campaign})))), needles)
}

// passTo ends turns until it is the combatant's, dropping a damage left to roll.
func (z *zoneTable) passTo(combatant string) {
	for range 20 {
		cur := must(z.master.combat.GetEncounter(z.t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: z.campaign}))).GetEncounter()
		if cur.GetCurrentCombatantId() == combatant {
			return
		}
		must(z.master.combat.EndTurn(z.t.Context(), rq(&playv1.EndTurnRequest{
			CampaignId: z.campaign, EncounterId: z.enc.GetId(), IdempotencyKey: newKey(), ExpectedCombatantId: cur.GetCurrentCombatantId(), ExpectedRound: cur.GetRound(), DiscardPendingDamage: true,
		})))
	}
	z.t.Fatalf("the turn of %s never came", combatant)
}

// masterStrikes has the master attack the wizard with the creature's first attack that lists him.
func (z *zoneTable) masterStrikes(creature string) {
	z.passTo(creature)
	opts := must(z.master.combat.GetTurnOptions(z.t.Context(), rq(&playv1.GetTurnOptionsRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: creature})))
	must(z.master.combat.RollAttack(z.t.Context(), rq(&playv1.RollAttackRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), AttackerId: creature, AttackKey: opts.GetAttackTargets()[0].GetAttackKey(), TargetId: z.wizardC,
		IdempotencyKey: newKey(), Roll: &playv1.RollAttackRequest_RollInApp{RollInApp: true}, ConfirmedRules: []playv1.MasterRule{playv1.MasterRule_MASTER_RULE_REACH},
	})))
}

// quietStrike checks that the attacked player reads, of the creature's attack, no mode and no circumstance of it.
func (z *zoneTable) quietStrike(t *testing.T, creature string) {
	t.Helper()
	log := must(z.ana.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()})))
	lines := 0
	for _, round := range log.GetRounds() {
		for _, e := range round.GetEntries() {
			if e.GetKind() != playv1.CombatLogKind_COMBAT_LOG_KIND_ATTACK || e.GetActorId() != creature {
				continue
			}
			lines++
			requireClean(t, "the attacked player", "the creature's attack", jsonOf(e), []string{"ADVANTAGE_SOURCE_KIND", "ROLL_MODE", "não vê"})
		}
	}
	if lines != 1 {
		t.Fatalf("the attacked player reads %d lines of the creature's attack, want 1", lines)
	}
}

func playDark(t *testing.T, key string) darkRun {
	t.Helper()
	z, id := darkCreature(t, key, false)
	z.untilTurn(z.wizardC)
	out := darkRun{offer: z.spellOffer(z.ana, id), master: z.spellOffer(z.master, id)}
	res := must(z.ana.combat.CastSpell(t.Context(), rq(&playv1.CastSpellRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), CasterId: z.wizardC, SpellKey: acidArrow, Slot: &playv1.SpellSlot{Level: 2},
		Targets: []*playv1.SpellTarget{{CombatantId: id}}, IdempotencyKey: newKey(), Roll: &playv1.CastSpellRequest_RollInApp{RollInApp: true},
	})))
	out.cast = res.GetCast().GetTargets()[0].GetAttackSources()
	z.masterStrikes(id)
	z.quietDark(t, key, z.caio)
	z.quietStrike(t, id)
	z.passTo(z.wizardC)
	z.forceMove(id, wizardCol+1, wizardRow) // within reach of his weapon
	opts := must(z.ana.combat.GetTurnOptions(t.Context(), rq(&playv1.GetTurnOptionsRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.wizardC})))
	out.weapon = must(z.ana.combat.RollAttack(t.Context(), rq(&playv1.RollAttackRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), AttackerId: z.wizardC, AttackKey: opts.GetAttackTargets()[0].GetAttackKey(), TargetId: id,
		IdempotencyKey: newKey(), Roll: &playv1.RollAttackRequest_RollInApp{RollInApp: true},
	})))
	return out
}

func TestWhatACreatureSeesInTheDarkIsTheMasters(t *testing.T) {
	seeing, blind := playDark(t, "monster:orc"), playDark(t, "monster:bandit")
	other := playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_OTHER_SOURCE
	if got := seeing.offer.GetSources(); len(got) != 0 || len(seeing.cast) != 0 {
		t.Errorf("against the one with darkvision the player reads %v and %v, want nothing", got, seeing.cast)
	}
	if got := blind.offer.GetSources(); len(got) != 1 || got[0].GetKind() != other || len(blind.cast) != 1 || blind.cast[0].GetKind() != other {
		t.Errorf("against the one without it the player reads %v and %v, want one other source in each", got, blind.cast)
	}
	if !hasSource(blind.master.GetSources(), playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_UNSEEN_ATTACKER) {
		t.Errorf("the master reads %v, want the attacker that is not seen (the positive control)", blind.master.GetSources())
	}
	a, b := proto.CloneOf(seeing.offer), proto.CloneOf(blind.offer)
	for _, tg := range []*playv1.TargetInReach{a, b} {
		tg.CombatantId, tg.RollMode, tg.Sources = "", 0, nil
	}
	if !proto.Equal(a, b) {
		t.Errorf("the options differ beyond the mode and its source: %v and %v", a, b)
	}
	sameButTheDark(t, seeing.weapon, blind.weapon)
}

// sameButTheDark compares the answers of the two weapon attacks field by field: the roll differs only in its mode, its
// circumstance and its dice, and the rest in the ids of two fights and in what the dice gave.
func sameButTheDark(t *testing.T, seeing, blind *playv1.RollAttackResponse) {
	t.Helper()
	if got := blind.GetRoll().GetSources(); len(got) != 1 || got[0].GetKind() != playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_OTHER_SOURCE || len(seeing.GetRoll().GetSources()) != 0 {
		t.Errorf("the weapon attacks read %v and %v, want nothing and one other source", seeing.GetRoll().GetSources(), got)
	}
	a, b := proto.CloneOf(seeing), proto.CloneOf(blind)
	for _, r := range []*playv1.RollAttackResponse{a, b} {
		r.Encounter, r.PendingDamage = nil, nil
		if roll := r.GetRoll(); roll != nil {
			roll.AttackerId, roll.TargetId, roll.Mode, roll.SuggestedMode, roll.Sources, roll.D20, roll.Outcome = "", "", 0, 0, nil, nil, 0
		}
	}
	if !proto.Equal(a, b) {
		t.Errorf("the weapon attacks differ beyond the mode, its source and the dice: %v and %v", a, b)
	}
}

// A creature the master hides attacks in the dark: whether it sees or not reaches nobody else.
func TestTheDarkOfAHiddenCreatureReachesNobody(t *testing.T) {
	for _, key := range []string{"monster:orc", "monster:bandit"} {
		t.Run(key, func(t *testing.T) {
			z, id := darkCreature(t, key, true)
			z.masterStrikes(id)
			z.quietDark(t, key, z.ana, z.caio)
		})
	}
}

// readWithZone is what Ana reads of her spell on the creature, in the options and in the cast, in a fight on a map without
// fog where a creature the master hides has cast the spell over it ("" for none).
func readWithZone(t *testing.T, spell string, level int32) (*playv1.TargetInReach, []*playv1.AdvantageSource, playv1.RollMode) {
	t.Helper()
	z := newZoneTableOf(t, &hiddenCaster{level: 5, spells: []string{"spell:darkness", "spell:fog-cloud"}}, acidArrow)
	must(z.master.maps.SetMapFog(t.Context(), rq(&mapsv1.SetMapFogRequest{CampaignId: z.campaign, MapId: z.fogMap, FogEnabled: new(false)})))
	if spell != "" {
		z.untilTurn(z.casterC)
		z.cast(z.master, z.casterC, spell, level, foeCol+2, foeRow)
	}
	z.untilTurn(z.wizardC)
	offer := z.spellOffer(z.ana, z.foeC)
	res := must(z.ana.combat.CastSpell(t.Context(), rq(&playv1.CastSpellRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), CasterId: z.wizardC, SpellKey: acidArrow, Slot: &playv1.SpellSlot{Level: 2},
		Targets: []*playv1.SpellTarget{{CombatantId: z.foeC}}, IdempotencyKey: newKey(), Roll: &playv1.CastSpellRequest_RollInApp{RollInApp: true},
	})))
	tg := res.GetCast().GetTargets()[0]
	offer.CombatantId = "" // the fights are two campaigns
	return offer, tg.GetAttackSources(), tg.GetAttackMode()
}

// The zone of a creature the master hides changes the mode of a player's roll on it (RN-10): beside the same fight with no
// zone, only the mode and the one "Outra fonte" that explains it differ, on a map without fog. A cloud on the target
// hides each from the other, which cancels, and nothing at all differs.
func TestAHiddenCreaturesZoneShowsOnlyTheModeItGives(t *testing.T) {
	none, noneCast, noneMode := readWithZone(t, "", 0)
	dark, darkCast, darkMode := readWithZone(t, "spell:darkness", 2)
	cloud, cloudCast, cloudMode := readWithZone(t, "spell:fog-cloud", 1)
	other := playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_OTHER_SOURCE
	normal, dis := playv1.RollMode_ROLL_MODE_NORMAL, playv1.RollMode_ROLL_MODE_DISADVANTAGE
	if len(none.GetSources()) != 0 || len(noneCast) != 0 || noneMode != normal || none.GetRollMode() != normal {
		t.Errorf("with no zone the player reads %v and %v (%v)", none, noneCast, noneMode)
	}
	if len(cloud.GetSources()) != 0 || len(cloudCast) != 0 || cloudMode != normal || !proto.Equal(cloud, none) {
		t.Errorf("with the cloud the player reads %v and %v (%v), want what they read with none", cloud, cloudCast, cloudMode)
	}
	if got := dark.GetSources(); len(got) != 1 || got[0].GetKind() != other || len(darkCast) != 1 || darkCast[0].GetKind() != other || darkMode != dis {
		t.Errorf("with the Darkness the player reads %v and %v (%v), want one other source in each", got, darkCast, darkMode)
	}
	dark.RollMode, dark.Sources = none.GetRollMode(), nil
	if !proto.Equal(dark, none) {
		t.Errorf("the options differ beyond the mode and its source: %v and %v", dark, none)
	}
}
