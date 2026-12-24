package play

import (
	"context"
	"fmt"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// "Deixar passar" on a READIED window whose use waits (ready_answer.go). The master alone may pass it when every hold of the
// use is a question of its roller that can no longer be answered: the answer would look for who it is made at and not find
// them. Such a pass closes the question (forgetHold), and its event is marked so that it is not undone (chainReadied).

// useHold is what holds the use of a READIED window.
type useHold struct {
	held bool
	// unanswerable are the questions that hold the use, when none of its holds can ever be answered: the master may pass it.
	unanswerable []playdb.InspirationHold
}

// readiedWaitingOn reads the holds of the window's use. answerable says a question of it can still be answered; a use held by
// reaction windows too is not the master's to pass.
func readiedWaitingOn(ctx context.Context, q *playdb.Queries, encID, windowID string, answerable func(playdb.InspirationHold) (bool, error)) (useHold, error) {
	asked, err := q.ListOpenInspirationHoldsOfEncounter(ctx, &encID)
	if err != nil {
		return useHold{}, fmt.Errorf("list the held rolls: %w", err)
	}
	waiting, err := q.ListHeldReactionHolds(ctx, encID)
	if err != nil {
		return useHold{}, fmt.Errorf("list the held actions: %w", err)
	}
	attack, cast := useOfWindow(ctx, q, encID, windowID)
	attacks, casts := heldRequests(nil, waiting)
	if held, err := anyHeld(attacks, casts, attack, cast); held || err != nil {
		return useHold{held: held}, err
	}
	out := useHold{}
	for _, h := range asked {
		attacks, casts := heldRequests([]playdb.InspirationHold{h}, nil)
		held, err := anyHeld(attacks, casts, attack, cast)
		if err != nil {
			return useHold{}, err
		}
		if !held {
			continue
		}
		open, err := answerable(h)
		if err != nil || open {
			return useHold{held: true}, err
		}
		out.held, out.unanswerable = true, append(out.unanswerable, h)
	}
	return out, nil
}

// answerStillFinds says the answer of a held attack or spell would find who it is made at. It runs the lookup of the answer's
// own path (attackFlow.findTarget, castFlow.findTargets) with the eyes that path picks targets with, so the two never differ.
func answerStillFinds(ctx context.Context, h playdb.InspirationHold, cs []playdb.Combatant, sees combatViewer) (bool, error) {
	if heldKind(h.Kind) == heldWeaponAttack {
		req := &playv1.RollAttackRequest{}
		if err := proto.Unmarshal(h.Request, req); err != nil {
			return false, fmt.Errorf("read a held attack: %w", err)
		}
		call, err := readAttackCall(req)
		if err != nil {
			return false, err
		}
		f := &attackFlow{req: req, call: call, cs: cs, sees: sees}
		return f.findTarget(ctx) == nil, nil
	}
	req := &playv1.CastSpellRequest{}
	if err := proto.Unmarshal(h.Request, req); err != nil {
		return false, fmt.Errorf("read a held cast: %w", err)
	}
	var call castCall
	if err := call.readBody(req); err != nil {
		return false, err
	}
	f := &castFlow{req: req, cs: cs, sees: sees, targets: call.targets}
	return f.findTargets(ctx) == nil, nil
}

// answererOfHeld is who the path of a held roll runs as when the master answers it, the answerer who reaches the most: a
// weapon attack runs as the master, any other roll as its roller.
func answererOfHeld(master authz.Membership, h playdb.InspirationHold, actor playdb.Combatant) authz.Membership {
	if heldKind(h.Kind) == heldWeaponAttack || h.UserID == master.UserID {
		return master
	}
	role := authz.RoleMaster
	if actor.UserID != nil && *actor.UserID == h.UserID {
		role = authz.RolePlayer
	}
	return authz.Membership{CampaignID: master.CampaignID, UserID: h.UserID, Role: role}
}

// readiedWaitingIn is readiedWaitingOn inside a change.
func readiedWaitingIn(ctx context.Context, c *combatTx, m authz.Membership, windowID string) (useHold, error) {
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return useHold{}, err
	}
	return readiedWaitingOn(ctx, c.q, c.enc.ID, windowID, func(h playdb.InspirationHold) (bool, error) {
		actor, ok := combatantByID(cs, deref(h.CombatantID))
		if !ok {
			return false, nil
		}
		v := c.viewer(answererOfHeld(m, h, actor), cs)
		return answerStillFinds(ctx, h, cs, c.actorSight(v, cs, actor))
	})
}

// passHeldUse lets the pass of a held use go on: the master's, when no question of it can be answered, which it closes, giving
// back what their rolls spent. Every other pass of a held use is refused. closed says a question was closed.
func passHeldUse(ctx context.Context, c *combatTx, m authz.Membership, windowID string) (closed bool, err error) {
	if !c.master {
		return false, mustNotBeHeld(ctx, c.q, c.enc.ID, windowID)
	}
	w, err := readiedWaitingIn(ctx, c, m, windowID)
	if err != nil || !w.held {
		return false, err
	}
	if len(w.unanswerable) == 0 {
		return false, mustNotBeHeld(ctx, c.q, c.enc.ID, windowID)
	}
	for _, h := range w.unanswerable {
		if err := forgetHold(ctx, combatGate(c), h.ID); err != nil {
			return false, err
		}
	}
	return true, nil
}

// readiedWaiting is readiedWaitingOn for the master's read of the window.
func (wv *windowView) readiedWaiting(windowID string) (useHold, error) {
	return readiedWaitingOn(wv.ctx, wv.s.queries, wv.d.enc.ID, windowID, func(h playdb.InspirationHold) (bool, error) {
		actor, ok := combatantByID(wv.d.cs, deref(h.CombatantID))
		if !ok {
			return false, nil
		}
		v, sight, err := wv.s.viewerWith(wv.ctx, answererOfHeld(wv.m, h, actor), wv.d.enc, wv.d.cs)
		if err != nil {
			return false, err
		}
		sees, _, err := wv.s.actorSightFor(wv.ctx, wv.m, wv.d.enc, wv.d.cs, v, sight, actor)
		if err != nil {
			return false, err
		}
		return answerStillFinds(wv.ctx, h, wv.d.cs, sees)
	})
}
