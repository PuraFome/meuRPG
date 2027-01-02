package leaktest

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	campaignsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaigns/v1"
	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// The vitals of a character at 0 hit points carry its death save counts, and go to the master and the character's own
// player alone (RN-10, RN-24), whatever the table shows of death saves in a fight.

// countsIn lists the death save counts of every copy of the character's vitals anywhere in a message, as "successes/failures".
func countsIn(m protoreflect.Message, characterID string) []string {
	var out []string
	if d := m.Descriptor(); d.FullName() == (&playv1.CharacterVitals{}).ProtoReflect().Descriptor().FullName() {
		if get := func(n protoreflect.Name) protoreflect.Value { return m.Get(d.Fields().ByName(n)) }; get("character_id").String() == characterID {
			out = append(out, fmt.Sprintf("%d/%d", get("death_successes").Int(), get("death_failures").Int()))
		}
	}
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.IsMap():
		case fd.Message() != nil && fd.IsList():
			for i := range v.List().Len() {
				out = append(out, countsIn(v.List().Get(i).Message(), characterID)...)
			}
		case fd.Message() != nil:
			out = append(out, countsIn(v.Message(), characterID)...)
		}
		return true
	})
	return out
}

func TestTheDeathSaveCountsOfTheVitalsAreTheMastersAndTheOwnersAlone(t *testing.T) {
	for name, shown := range map[string]campaignsv1.DeathSaveVisibility{
		"death saves hidden": campaignsv1.DeathSaveVisibility_DEATH_SAVE_VISIBILITY_OWNER_AND_MASTER,
		"death saves shown":  campaignsv1.DeathSaveVisibility_DEATH_SAVE_VISIBILITY_VISIBLE_TO_ALL,
	} {
		t.Run(name, func(t *testing.T) { checkDeathCountReaders(t, shown) })
	}
}

// nothingOfPensantus fails when the answer to another player holds her vitals.
func nothingOfPensantus(t *testing.T, w *world, what string, r reply) {
	t.Helper()
	if r.msg != nil {
		if got := countsIn(r.msg.ProtoReflect(), w.pens.GetId()); len(got) != 0 {
			t.Errorf("%s: another player's answer holds the character's vitals", what)
		}
	}
}

// anotherAsksForHer makes each request that answers with vitals, as the other player, on her character.
func anotherAsksForHer(t *testing.T, w *world, when string) {
	t.Helper()
	camp, id, encounter, pens := w.campaign, w.pens.GetId(), w.encounter.GetId(), w.combatant(w.pens).GetId()
	slot := &playv1.SpellSlot{Level: 1}
	for procedure, req := range map[string]proto.Message{
		playv1connect.PlayServiceGetLiveSessionProcedure:        &playv1.GetLiveSessionRequest{CampaignId: camp},
		playv1connect.PlayServiceAdjustCharacterVitalsProcedure: &playv1.AdjustCharacterVitalsRequest{CampaignId: camp, CharacterId: id, IdempotencyKey: newKey(), HitPointsCurrent: proto.Int32(1)},
		playv1connect.ResourceServiceTakeRestProcedure:          &playv1.TakeRestRequest{CampaignId: camp, Kind: playv1.RestKind_REST_KIND_LONG, IdempotencyKey: newKey()},
		playv1connect.ResourceServiceSpendHitDiceProcedure: &playv1.SpendHitDiceRequest{
			CampaignId: camp, CharacterId: id, Faces: 6, IdempotencyKey: newKey(),
			Roll: &playv1.SpendHitDiceRequest_RollInApp{RollInApp: true},
		},
		playv1connect.ResourceServiceUseArcaneRecoveryProcedure:     &playv1.UseArcaneRecoveryRequest{CampaignId: camp, CharacterId: id, IdempotencyKey: newKey()},
		playv1connect.ResourceServiceUseNaturalRecoveryProcedure:    &playv1.UseNaturalRecoveryRequest{CampaignId: camp, CharacterId: id, IdempotencyKey: newKey()},
		playv1connect.ResourceServiceCreateSpellSlotProcedure:       &playv1.CreateSpellSlotRequest{CampaignId: camp, EncounterId: encounter, ActorId: pens, SlotLevel: 1, IdempotencyKey: newKey()},
		playv1connect.ResourceServiceConvertSpellSlotProcedure:      &playv1.ConvertSpellSlotRequest{CampaignId: camp, EncounterId: encounter, ActorId: pens, SlotLevel: 1, IdempotencyKey: newKey()},
		playv1connect.ResourceServiceGiveBardicInspirationProcedure: &playv1.GiveBardicInspirationRequest{CampaignId: camp, EncounterId: encounter, ActorId: pens, TargetId: pens, IdempotencyKey: newKey()},
		playv1connect.PlayServiceAssumeWildShapeProcedure:           &playv1.AssumeWildShapeRequest{CampaignId: camp, CharacterId: id, BeastKey: "monster:wolf", IdempotencyKey: newKey()},
		playv1connect.PlayServiceLeaveWildShapeProcedure:            &playv1.LeaveWildShapeRequest{CampaignId: camp, CharacterId: id, IdempotencyKey: newKey()},
		playv1connect.PlayServiceStartFamiliarSightProcedure:        &playv1.StartFamiliarSightRequest{CampaignId: camp, CharacterId: id, IdempotencyKey: newKey()},
		playv1connect.PlayServiceStopFamiliarSightProcedure:         &playv1.StopFamiliarSightRequest{CampaignId: camp, CharacterId: id, IdempotencyKey: newKey()},
		playv1connect.PlayServiceCastSummonProcedure:                &playv1.CastSummonRequest{CampaignId: camp, CharacterId: id, SpellKey: "spell:find-familiar", Ritual: true},
		playv1connect.CastingServiceCastSpellOutsideCombatProcedure: &playv1.CastSpellOutsideCombatRequest{CampaignId: camp, CasterCharacterId: id, SpellKey: "spell:mage-armor", Slot: slot, IdempotencyKey: newKey()},
		playv1connect.ChargesServiceUseConsumableProcedure:          &playv1.UseConsumableRequest{CampaignId: camp, CharacterId: id, EntryId: w.pensPotion, IdempotencyKey: newKey(), RollInApp: true},
	} {
		nothingOfPensantus(t, w, when+": "+procedure, w.caio.call(procedure, req))
	}
}

// wantReadsCounts fails unless every copy of her vitals in the live session p reads has these counts.
func wantReadsCounts(t *testing.T, w *world, p *person, when, want string) {
	t.Helper()
	r := p.call(playv1connect.PlayServiceGetLiveSessionProcedure, &playv1.GetLiveSessionRequest{CampaignId: w.campaign})
	if !r.ok() {
		t.Fatalf("%s: %s reads the session: %d %s", when, p.name, r.status, r.body)
	}
	if got := countsIn(r.msg.ProtoReflect(), w.pens.GetId()); len(got) != 1 || got[0] != want {
		t.Errorf("%s: %s reads the counts %v, want %s", when, p.name, got, want)
	}
}

func checkDeathCountReaders(t *testing.T, shown campaignsv1.DeathSaveVisibility) {
	t.Helper()
	w := newWorld(t)
	ctx, m, ana, caio := t.Context(), w.master, w.ana, w.caio
	rules := must(m.campaigns.GetTableRules(ctx, rq(&campaignsv1.GetTableRulesRequest{CampaignId: w.campaign}))).GetRules()
	rules.DeathSaves = shown
	must(m.campaigns.SetTableRules(ctx, rq(&campaignsv1.SetTableRulesRequest{CampaignId: w.campaign, Rules: rules})))
	watchers := map[*person]*streamWatcher{m: w.watchStream(m), ana: w.watchStream(ana), caio: w.watchStream(caio)}
	encounter := w.encounter.GetId()

	pensRollsASuccess(t, w)
	wantReadsCounts(t, w, m, "in the fight", "1/1")
	wantReadsCounts(t, w, ana, "in the fight", "1/1")

	w.pensPotion = w.holds(w.pens, "item:potion-of-healing-common")
	anotherAsksForHer(t, w, "in the fight")

	must(m.combat.EndEncounter(ctx, rq(&playv1.EndEncounterRequest{CampaignId: w.campaign, EncounterId: encounter, IdempotencyKey: newKey()})))
	wantReadsCounts(t, w, m, "after the fight", "1/1")
	wantReadsCounts(t, w, ana, "after the fight", "1/1")
	anotherAsksForHer(t, w, "after the fight")

	ownersKeyAgain(t, w)
	giftsToHer(t, w)
	mastersKeyAgain(t, w)

	must(m.play.EndGameSession(ctx, rq(&playv1.EndGameSessionRequest{CampaignId: w.campaign, GameSessionId: w.session})))
	for p, sw := range watchers {
		select {
		case <-sw.done:
		case <-time.After(30 * time.Second):
			t.Fatalf("%s's stream did not end with the session", p.name)
		}
		var heard []string
		for _, ev := range sw.events {
			heard = append(heard, countsIn(ev.ProtoReflect(), w.pens.GetId())...)
			if p != caio {
				continue
			}
			body, err := protojson.Marshal(ev)
			if err != nil {
				t.Fatalf("marshal an event: %v", err)
			}
			nothingOfPensantus(t, w, "the stream", reply{status: 200, body: body, msg: ev})
		}
		if p != caio && !slices.Contains(heard, "1/1") {
			t.Errorf("%s's stream heard the counts %v, want 1/1 among them", p.name, heard)
		}
	}
}

// ownersKeyAgain has the other player send a key the owner used: she spends a hit die while she can, then falls again.
func ownersKeyAgain(t *testing.T, w *world) {
	t.Helper()
	ctx, m, ana, caio := t.Context(), w.master, w.ana, w.caio
	set := func(hp int32) {
		t.Helper()
		must(m.play.AdjustCharacterVitals(ctx, rq(&playv1.AdjustCharacterVitalsRequest{
			CampaignId: w.campaign, CharacterId: w.pens.GetId(), IdempotencyKey: newKey(), ExpectedRevision: m.revisionOf(w, w.pens.GetId()), HitPointsCurrent: &hp,
		})))
	}
	set(1)
	if r := m.call(playv1connect.ResourceServiceTakeRestProcedure, &playv1.TakeRestRequest{CampaignId: w.campaign, Kind: playv1.RestKind_REST_KIND_SHORT, IdempotencyKey: newKey()}); !r.ok() {
		t.Fatalf("the short rest: %d %s", r.status, r.body)
	}
	spend := &playv1.SpendHitDiceRequest{CampaignId: w.campaign, CharacterId: w.pens.GetId(), Faces: 6, IdempotencyKey: newKey(), Roll: &playv1.SpendHitDiceRequest_RollInApp{RollInApp: true}}
	if r := ana.call(playv1connect.ResourceServiceSpendHitDiceProcedure, spend); !r.ok() {
		t.Fatalf("the owner spends a hit die: %d %s", r.status, r.body)
	}
	set(0)
	if _, err := w.pool.Exec(ctx, `UPDATE character_vitals SET death_successes = 1, death_failures = 1 WHERE character_id = $1`, w.pens.GetId()); err != nil {
		t.Fatalf("the counts: %v", err)
	}
	nothingOfPensantus(t, w, "the owner's key again", caio.call(playv1connect.ResourceServiceSpendHitDiceProcedure, spend))
	again := ana.call(playv1connect.ResourceServiceSpendHitDiceProcedure, spend)
	if !again.ok() || fmt.Sprint(countsIn(again.msg.ProtoReflect(), w.pens.GetId())) != "[1/1]" {
		t.Errorf("the owner's repeat reads %d %s, want her vitals with the counts", again.status, again.body)
	}
}

// giftsToHer has the other player give her a bard's die and a potion: neither answers with her vitals.
func giftsToHer(t *testing.T, w *world) {
	t.Helper()
	ctx, m, caio := t.Context(), w.master, w.caio
	sheet := w.fullSheet("class:bard", "race:human", 3)
	sheet.GetFull().Classes[0].Subclass = &charactersv1.ClassLevel_SubclassKey{SubclassKey: "subclass:lore"}
	cur := must(m.characters.GetCharacter(ctx, rq(&charactersv1.GetCharacterRequest{CampaignId: w.campaign, CharacterId: w.toren.GetId()}))).GetCharacter()
	w.toren = must(m.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
		CampaignId: w.campaign, CharacterId: cur.GetId(), Revision: cur.GetRevision(), Name: cur.GetName(), Sheet: sheet,
	}))).GetCharacter()
	die := caio.call(playv1connect.ResourceServiceGiveBardicInspirationOutsideProcedure, &playv1.GiveBardicInspirationOutsideRequest{
		CampaignId: w.campaign, TargetCharacterId: w.pens.GetId(), IdempotencyKey: newKey(),
	})
	if !die.ok() {
		t.Errorf("the bard's die: %d %s", die.status, die.body)
	}
	nothingOfPensantus(t, w, "a bard's die to her", die)
	potion := w.holds(w.toren, "item:potion-of-healing-common")
	given := caio.call(playv1connect.ChargesServiceUseConsumableProcedure, &playv1.UseConsumableRequest{
		CampaignId: w.campaign, CharacterId: w.toren.GetId(), EntryId: potion, TargetCharacterId: w.pens.GetId(), IdempotencyKey: newKey(), RollInApp: true,
	})
	if !given.ok() {
		t.Errorf("the potion given to her: %d %s", given.status, given.body)
	}
	nothingOfPensantus(t, w, "a potion given to her", given)
}

// mastersKeyAgain has the other player send the key of an end of Aid on her, which the master's answer holds her vitals for.
func mastersKeyAgain(t *testing.T, w *world) {
	t.Helper()
	ctx, m, caio := t.Context(), w.master, w.caio
	sheet := w.fullSheet("class:cleric", "race:human", 3)
	sheet.GetFull().Classes[0].Subclass = &charactersv1.ClassLevel_SubclassKey{SubclassKey: "subclass:life"}
	sheet.GetFull().PreparedSpellKeys = []string{"spell:aid"}
	cur := must(m.characters.GetCharacter(ctx, rq(&charactersv1.GetCharacterRequest{CampaignId: w.campaign, CharacterId: w.toren.GetId()}))).GetCharacter()
	w.toren = must(m.characters.UpdateCharacter(ctx, rq(&charactersv1.UpdateCharacterRequest{
		CampaignId: w.campaign, CharacterId: cur.GetId(), Revision: cur.GetRevision(), Name: cur.GetName(), Sheet: sheet,
	}))).GetCharacter()
	w.place(w.fogMap, w.toren.GetId(), 10, 13) // Aid asks reach: the two stand on one square
	w.place(w.fogMap, w.pens.GetId(), 10, 13)
	cast := must(caio.casting.CastSpellOutsideCombat(ctx, rq(&playv1.CastSpellOutsideCombatRequest{
		CampaignId: w.campaign, CasterCharacterId: w.toren.GetId(), SpellKey: "spell:aid", Slot: &playv1.SpellSlot{Level: 2},
		TargetIds: []string{w.pens.GetId()}, IdempotencyKey: newKey(),
	}))).GetCast()
	end := &playv1.EndActiveSpellRequest{CampaignId: w.campaign, CastId: cast.GetId(), IdempotencyKey: newKey()}
	first := m.call(playv1connect.CastingServiceEndActiveSpellProcedure, end)
	if !first.ok() || len(countsIn(first.msg.ProtoReflect(), w.pens.GetId())) == 0 {
		t.Fatalf("the master ends Aid on her: %d %s, want her vitals in the answer", first.status, first.body)
	}
	nothingOfPensantus(t, w, "the master's key again", caio.call(playv1connect.CastingServiceEndActiveSpellProcedure, end))
}

// pensRollsASuccess has her turn come again and rolls a success, over the failure the fixture left.
func pensRollsASuccess(t *testing.T, w *world) {
	t.Helper()
	ctx, m, ana := t.Context(), w.master, w.ana
	encounter, pens := w.encounter.GetId(), w.combatant(w.pens).GetId()
	for range 60 {
		cur := must(m.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter()
		if w.combatantOf(cur, w.pens.GetId()).GetDeathSaveDue() {
			break
		}
		must(m.combat.EndTurn(ctx, rq(&playv1.EndTurnRequest{CampaignId: w.campaign, EncounterId: encounter, IdempotencyKey: newKey(), ExpectedCombatantId: cur.GetCurrentCombatantId(), ExpectedRound: cur.GetRound()})))
	}
	must(ana.combat.RollDeathSave(ctx, rq(&playv1.RollDeathSaveRequest{
		CampaignId: w.campaign, EncounterId: encounter, CombatantId: pens, IdempotencyKey: newKey(), Roll: &playv1.RollDeathSaveRequest_D20Face{D20Face: 12},
	})))
}
