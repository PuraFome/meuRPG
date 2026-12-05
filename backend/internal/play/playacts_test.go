package play

import (
	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/scenariotest"
)

// The acts of the play scenarios' runner, by name. An act of a character is made by its player, one of a
// creature and every master's step by the master. An act the table lacks fails its scenario.
var playActs = map[string]func(*play, scenariotest.ActArgs){
	"attack":   (*play).attack,
	"stand_up": (*play).standUp,
	"end_turn": (*play).endTurn,
}

// runAct plays an act and leaves its result in p.actErr: nil for accepted, the refusal otherwise.
func (p *play) runAct(a scenariotest.Act) {
	act, ok := playActs[a.Name]
	if !ok {
		fail("the runner does not play act %s", a.Name)
	}
	p.actErr = nil
	act(p, a.Args)
}

// caller is the user an act of a label is made as: the character's player, or the master.
func (p *play) caller(label string) *user {
	if u, ok := p.players[label]; ok {
		return u
	}
	return p.master
}

// refused records the result of a call and says whether it was a refusal.
func (p *play) refused(err error) bool {
	p.actErr = err
	return err != nil
}

// attack rolls the attack in the app, then the damage of a hit and, for a character's target, its landing.
func (p *play) attack(a scenariotest.ActArgs) {
	u := p.caller(a.Who)
	req := &playv1.RollAttackRequest{
		CampaignId: p.camp, EncounterId: p.encID, AttackerId: p.id(a.Who), AttackKey: a.Weapon, TargetId: p.id(a.Target),
		IdempotencyKey: newKey(), Roll: &playv1.RollAttackRequest_RollInApp{RollInApp: true},
		AsReaction: a.AsReaction || a.AnswersOffer != "", ModeReason: a.Reason,
	}
	if a.RollMode != "" {
		req.RollMode = playv1.RollMode(playv1.RollMode_value["ROLL_MODE_"+upper(a.RollMode)])
	}
	if a.AnswersOffer != "" {
		req.OpportunityOfferId = p.offerID(a.AnswersOffer, a.Who)
	}
	res, err := u.combat.RollAttack(p.ctx, connect.NewRequest(req))
	if p.refused(err) {
		return
	}
	p.rolls = append(p.rolls, res.Msg.GetRoll())
	p.declineHeld(res.Msg.GetHeldRollOffer())
	if pd := res.Msg.GetPendingDamage(); pd != nil {
		p.rollDamage(u, a, pd)
	}
}

// offerID is the opportunity offer the mover's move made to the reactor.
func (p *play) offerID(mover, reactor string) string {
	for _, o := range p.encounter().GetOpportunityOffers() {
		if o.GetMoverLabel() == mover && o.GetReactorLabel() == reactor {
			return o.GetId()
		}
	}
	fail("no opportunity offer of %s to %s", mover, reactor)
	return ""
}

// rollDamage rolls the damage of a hit with the scenario's extras alone, and applies a damage that waits for the master.
func (p *play) rollDamage(u *user, a scenariotest.ActArgs, pd *playv1.PendingDamage) {
	req := &playv1.RollDamageRequest{
		CampaignId: p.camp, EncounterId: p.encID, PendingDamageId: pd.GetId(), IdempotencyKey: newKey(),
		Roll: &playv1.RollDamageRequest_RollInApp{RollInApp: true}, ExtrasChosen: true, SelectedExtras: selectedExtras(a.Extras),
	}
	res, err := u.combat.RollDamage(p.ctx, connect.NewRequest(req))
	if p.refused(err) {
		return
	}
	if landing := res.Msg.GetPendingDamage(); landing.GetStatus() == playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_ROLLED {
		_, err := p.master.combat.ApplyPendingDamage(p.ctx, connect.NewRequest(&playv1.ApplyPendingDamageRequest{
			CampaignId: p.camp, EncounterId: p.encID, PendingDamageId: landing.GetId(), IdempotencyKey: newKey(),
		}))
		p.refused(err)
	}
}

func selectedExtras(extras []scenariotest.Extra) []*playv1.SelectedExtra {
	out := []*playv1.SelectedExtra{}
	for _, e := range extras {
		x := &playv1.SelectedExtra{Key: e.Key}
		if e.Slot != nil {
			x.SlotLevel, x.Pact = int32(e.Slot.Level), e.Slot.Pact
		}
		out = append(out, x)
	}
	return out
}

// declineHeld answers every held roll question with no.
func (p *play) declineHeld(offer *playv1.HeldRollOffer) {
	for offer != nil {
		p.h.afterThePlayersChance()
		req := &playv1.AnswerHeldRollRequest{CampaignId: p.camp, HoldId: offer.GetHoldId(), IdempotencyKey: newKey()}
		declineInto(req, offer)
		offer = call(p, p.master.resource.AnswerHeldRoll, req).GetNext()
	}
}

// declineInto sets the answer that uses nothing, for the question of the offer.
func declineInto(req *playv1.AnswerHeldRollRequest, offer *playv1.HeldRollOffer) {
	switch offer.GetQuestion().(type) {
	case *playv1.HeldRollOffer_Lucky:
		req.Answer = &playv1.AnswerHeldRollRequest_Lucky{Lucky: &playv1.LuckyAnswer{}}
		return
	case *playv1.HeldRollOffer_Die:
		req.Answer = &playv1.AnswerHeldRollRequest_Die{Die: &playv1.DieAnswer{}}
		return
	case *playv1.HeldRollOffer_Indomitable:
		req.Answer = &playv1.AnswerHeldRollRequest_Indomitable{Indomitable: &playv1.IndomitableAnswer{}}
		return
	case *playv1.HeldRollOffer_StrokeOfLuck:
		req.Answer = &playv1.AnswerHeldRollRequest_StrokeOfLuck{StrokeOfLuck: &playv1.StrokeOfLuckAnswer{}}
		return
	case *playv1.HeldRollOffer_Reroll:
		req.Answer = &playv1.AnswerHeldRollRequest_Reroll{Reroll: &playv1.RerollAnswer{}}
		return
	case *playv1.HeldRollOffer_CuttingWords:
		req.Answer = &playv1.AnswerHeldRollRequest_CuttingWords{CuttingWords: &playv1.CuttingWordsAnswer{}}
		return
	}
	fail("the runner cannot decline the held roll %v", offer.GetKind())
}

func (p *play) standUp(a scenariotest.ActArgs) {
	_, err := p.caller(a.Who).combat.StandUp(p.ctx, connect.NewRequest(&playv1.StandUpRequest{
		CampaignId: p.camp, EncounterId: p.encID, CombatantId: p.id(a.Who), IdempotencyKey: newKey(),
	}))
	p.refused(err)
}

func (p *play) endTurn(a scenariotest.ActArgs) {
	_, err := p.caller(a.Who).combat.EndTurn(p.ctx, connect.NewRequest(&playv1.EndTurnRequest{
		CampaignId: p.camp, EncounterId: p.encID, IdempotencyKey: newKey(), ExpectedCombatantId: p.id(a.Who),
	}))
	p.refused(err)
}
