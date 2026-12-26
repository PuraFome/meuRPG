package leaktest

import (
	"bytes"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The mode of an offered attack and its sources are read by whoever may answer it (RN-10): the mover's player and a third
// player read neither, and a source the master hides is "Outra fonte" to the reactor's player.

// offersWire are the offers p reads, as they travel.
func (rt *rollsTable) offersWire(t *testing.T, p *person) []byte {
	t.Helper()
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(&playv1.Encounter{OpportunityOffers: rt.encounterOf(p).GetOpportunityOffers()})
	if err != nil {
		t.Fatalf("marshal the offers: %v", err)
	}
	return b
}

func TestOfferedAttackModeIsNotReadByTheMoversPlayerNorAThird(t *testing.T) {
	rt := newRollsTable(t)
	rt.toTurn(labelToren)
	rt.encounter = rt.encounterOf(rt.master)
	must(rt.master.combat.MoveCombatant(t.Context(), rq(&playv1.MoveCombatantRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[labelToren], IdempotencyKey: newKey(), Col: 3, Row: 9,
	})))
	masterMode := func() playv1.RollMode {
		offers := rt.encounterOf(rt.master).GetOpportunityOffers()
		i := slices.IndexFunc(offers, func(o *playv1.OpportunityOffer) bool { return o.GetReactorId() == rt.ids["Bandido"] })
		if i < 0 || len(offers[i].GetAttacks()) == 0 {
			t.Fatalf("the master reads the offers %v, want the Bandido's with an attack (the positive control)", offers)
		}
		return offers[i].GetAttacks()[0].GetRollMode()
	}
	was := masterMode()
	mover, third := rt.offersWire(t, rt.caio), rt.offersWire(t, rt.ana)
	must(rt.master.combat.SetCombatantConditions(t.Context(), rq(&playv1.SetCombatantConditionsRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[labelToren], IdempotencyKey: newKey(),
		Conditions: &playv1.ConditionList{Keys: []string{sharedCondition}},
	})))
	if now := masterMode(); now == was {
		t.Fatalf("the mode stayed %v with the mover prone, so the comparison proves nothing", now)
	}
	if got := rt.offersWire(t, rt.caio); len(mover) == 0 || !bytes.Equal(got, mover) {
		t.Errorf("the mover's player reads the offers %q, want as before %q", got, mover)
	}
	if got := rt.offersWire(t, rt.ana); len(third) != 0 || len(got) != 0 {
		t.Errorf("the third player reads the offers %q then %q, want none", third, got)
	}
	for _, o := range rt.encounterOf(rt.caio).GetOpportunityOffers() {
		if len(o.GetAttacks()) != 0 {
			t.Errorf("the mover's player reads the attacks %v", o.GetAttacks())
		}
	}
}

func TestOfferedAttackHiddenSourceIsOutraFonteToTheReactorsPlayer(t *testing.T) {
	rt := skeletonProvokes(t) // Toren, Caio's, may answer
	rt.encounter = rt.encounterOf(rt.master)
	third := rt.offersWire(t, rt.ana)
	must(rt.master.lasting.AddLastingEffect(t.Context(), rq(&playv1.AddLastingEffectRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), IdempotencyKey: newKey(), CatalogKey: sharedCondition,
		TargetIds: []string{rt.ids["Esqueleto"]}, PlayerVisible: new(false),
	})))
	read := func(p *person) *playv1.OpportunityAttack {
		offers := rt.encounterOf(p).GetOpportunityOffers()
		if len(offers) != 1 || len(offers[0].GetAttacks()) == 0 {
			t.Fatalf("%s reads the offers %v, want Toren's with an attack", p.name, offers)
		}
		return offers[0].GetAttacks()[0]
	}
	if got := read(rt.master); !hasSource(got.GetSources(), playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_PRONE_TARGET) {
		t.Fatalf("the master reads %v, want the prone target among the sources (the positive control)", got)
	}
	got := read(rt.caio)
	if got.GetRollMode() != playv1.RollMode_ROLL_MODE_ADVANTAGE || len(got.GetSources()) != 1 || got.GetSources()[0].GetKind() != playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_OTHER_SOURCE {
		t.Errorf("the reactor's player reads %v, want advantage from \"Outra fonte\" alone", got)
	}
	if bytes.Contains(rt.offersWire(t, rt.caio), []byte("Derrubado")) {
		t.Error("the reactor's player's offers name the hidden condition")
	}
	if now := rt.offersWire(t, rt.ana); len(third) != 0 || len(now) != 0 {
		t.Errorf("the third player reads the offers %q then %q, want none", third, now)
	}
}

// The offer is judged on the square the mover left, so it stays when the mover ends out of the reactor's player's sight:
// that player still reads the mode, which says how many d20 to type, and no longer why.
func TestOfferedAttackNamesNoSourceOfAMoverOutOfTheReactorsPlayersSight(t *testing.T) {
	rt := skeletonProvokes(t) // Toren, Caio's, may answer
	rt.encounter = rt.encounterOf(rt.master)
	skeleton := rt.ids["Esqueleto"]
	must(rt.master.combat.SetCombatantConditions(t.Context(), rq(&playv1.SetCombatantConditionsRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: skeleton, IdempotencyKey: newKey(),
		Conditions: &playv1.ConditionList{Keys: []string{sharedCondition}},
	})))
	check := func(when string, p *person, sources int) {
		t.Helper()
		offers := rt.encounterOf(p).GetOpportunityOffers()
		if len(offers) != 1 || len(offers[0].GetAttacks()) == 0 {
			t.Fatalf("%s: %s reads the offers %v, want Toren's with an attack", when, p.name, offers)
		}
		got := offers[0].GetAttacks()[0]
		if got.GetRollMode() != playv1.RollMode_ROLL_MODE_ADVANTAGE || len(got.GetSources()) != sources {
			t.Errorf("%s: %s reads mode %v with %v, want advantage with %d sources", when, p.name, got.GetRollMode(), got.GetSources(), sources)
		}
	}
	check("the mover seen", rt.caio, 1)
	// Behind the wall that halves the cave, where Toren's player does not see it.
	must(rt.master.combat.MoveCombatant(t.Context(), rq(&playv1.MoveCombatantRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: skeleton, IdempotencyKey: newKey(), Col: 20, Row: 5, Forced: true,
	})))
	if slices.ContainsFunc(rt.encounterOf(rt.caio).GetCombatants(), func(c *playv1.Combatant) bool { return c.GetId() == skeleton }) {
		t.Fatal("Toren's player still reads the skeleton, so the row proves nothing")
	}
	check("the mover out of sight", rt.caio, 0)
	check("the mover out of sight", rt.master, 1)
}
