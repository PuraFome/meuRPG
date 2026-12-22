package fight

import (
	"context"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// settleRounds bounds the passes over what waits: a damage may open a window,
// and its answer may leave a damage.
const settleRounds = 3

func request[T any](m *T) *connect.Request[T] { return connect.NewRequest(m) }

func (f *fight) read(ctx context.Context) {
	res, err := send(ctx, f, "GetEncounter", f.master().GetEncounter, &playv1.GetEncounterRequest{CampaignId: f.t.CampaignID})
	if err == nil {
		f.enc = res.GetEncounter()
	}
}

// settle answers the windows that wait and rolls and applies the damage that
// does.
func (f *fight) settle(ctx context.Context, actor *playv1.Combatant) {
	for range settleRounds {
		f.read(ctx)
		answered := f.answerWindows(ctx)
		damaged := actor != nil && f.damage(ctx, actor)
		if !answered && !damaged {
			return
		}
	}
}

func (f *fight) answerWindows(ctx context.Context) bool {
	answered := false
	for _, w := range f.enc.GetReactionWindows() {
		if w.GetStatus() != playv1.ReactionWindowStatus_REACTION_WINDOW_STATUS_OPEN {
			continue
		}
		answered = true
		reactor := f.t.Master
		if c := f.combatant(w.GetReactorId()); c != nil {
			reactor = f.person(c)
		}
		if w.GetConcentrationSave() != nil {
			_, _ = send(ctx, f, "ResolveConcentrationSave", f.clients[reactor].ResolveConcentrationSave, &playv1.ResolveConcentrationSaveRequest{
				CampaignId: f.t.CampaignID, EncounterId: f.enc.GetId(), WindowId: w.GetId(), IdempotencyKey: uuid.NewString(),
				Roll: &playv1.ResolveConcentrationSaveRequest_RollInApp{RollInApp: true},
			}) // counted by send
			continue
		}
		_, _ = send(ctx, f, "AnswerReaction", f.clients[reactor].AnswerReaction, &playv1.AnswerReactionRequest{
			CampaignId: f.t.CampaignID, EncounterId: f.enc.GetId(), WindowId: w.GetId(), IdempotencyKey: uuid.NewString(),
			Answer: playv1.ReactionChoice_REACTION_CHOICE_PASS,
		}) // counted by send
	}
	if answered {
		return true // the prompts are read again: a window's answer settles them
	}
	for _, p := range f.enc.GetReactionPrompts() {
		client := f.master()
		if c := f.combatant(p.GetTargetId()); c != nil {
			client = f.clients[f.person(c)]
		}
		_, err := send(ctx, f, "DeclineReaction", client.DeclineReaction, &playv1.DeclineReactionRequest{
			CampaignId: f.t.CampaignID, EncounterId: f.enc.GetId(), PendingDamageId: p.GetPendingDamageId(), IdempotencyKey: uuid.NewString(),
		})
		answered = answered || err == nil
	}
	return answered
}

// damage rolls what awaits a roll, as the attacker, and applies what was
// rolled, as the master. It says whether it did anything.
func (f *fight) damage(ctx context.Context, actor *playv1.Combatant) bool {
	res, err := send(ctx, f, "GetTurnOptions", f.master().GetTurnOptions, &playv1.GetTurnOptionsRequest{
		CampaignId: f.t.CampaignID, EncounterId: f.enc.GetId(), CombatantId: actor.GetId(),
	})
	if err != nil {
		return false
	}
	did := false
	for _, d := range res.GetPendingDamages() {
		if d.GetStatus() == playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_AWAITING_ROLL {
			rolled, err := send(ctx, f, "RollDamage", f.clients[f.person(actor)].RollDamage, &playv1.RollDamageRequest{
				CampaignId: f.t.CampaignID, EncounterId: f.enc.GetId(), PendingDamageId: d.GetId(), IdempotencyKey: uuid.NewString(),
				Roll: &playv1.RollDamageRequest_RollInApp{RollInApp: true},
			})
			if err != nil {
				continue
			}
			d, did = rolled.GetPendingDamage(), true
		}
		if d.GetStatus() == playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_ROLLED {
			_, err := send(ctx, f, "ApplyPendingDamage", f.master().ApplyPendingDamage, &playv1.ApplyPendingDamageRequest{
				CampaignId: f.t.CampaignID, EncounterId: f.enc.GetId(), PendingDamageId: d.GetId(), IdempotencyKey: uuid.NewString(),
			})
			did = did || err == nil
		}
	}
	return did
}

// restore brings back whoever lost half their hit points, so that nobody
// leaves the fight before its end.
func (f *fight) restore(ctx context.Context) {
	f.read(ctx)
	for _, c := range f.enc.GetCombatants() {
		most := c.GetHitPointsMax()
		if most == 0 || (c.GetHitPointsCurrent() > most/2 && !c.GetDefeated()) {
			continue
		}
		if c.GetKind() == playv1.CombatantKind_COMBATANT_KIND_PLAYER {
			play := f.t.Master.Play()
			_, _ = send(ctx, f, "AdjustCharacterVitals", play.AdjustCharacterVitals, &playv1.AdjustCharacterVitalsRequest{
				CampaignId: f.t.CampaignID, CharacterId: c.GetCharacterId(), HitPointsCurrent: &most, IdempotencyKey: uuid.NewString(),
			}) // counted by send
			continue
		}
		_, _ = send(ctx, f, "AdjustCombatantHitPoints", f.master().AdjustCombatantHitPoints, &playv1.AdjustCombatantHitPointsRequest{
			CampaignId: f.t.CampaignID, EncounterId: f.enc.GetId(), CombatantId: c.GetId(), IdempotencyKey: uuid.NewString(),
			Change: &playv1.AdjustCombatantHitPointsRequest_HitPoints{HitPoints: most},
		}) // counted by send
	}
}

// endTurn ends the turn as its player would; if refused, the master ends it
// and drops the damage that waits. When that fails too the fight cannot go on.
func (f *fight) endTurn(ctx context.Context, actor *playv1.Combatant) error {
	f.read(ctx)
	q := &playv1.EndTurnRequest{
		CampaignId: f.t.CampaignID, EncounterId: f.enc.GetId(), ExpectedCombatantId: f.enc.GetCurrentCombatantId(),
		ExpectedRound: f.enc.GetRound(), IdempotencyKey: uuid.NewString(),
	}
	client := f.master()
	if actor != nil {
		client = f.clients[f.person(actor)]
	}
	res, err := send(ctx, f, "EndTurn", client.EndTurn, q)
	if err != nil {
		q.IdempotencyKey, q.DiscardPendingDamage = uuid.NewString(), true
		res, err = send(ctx, f, "EndTurn (master)", f.master().EndTurn, q)
	}
	if err != nil {
		return err
	}
	f.enc = res.GetEncounter()
	f.stats.Turns++
	f.stats.Rounds = int(f.enc.GetRound())
	return nil
}
