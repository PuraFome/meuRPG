package play

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"connectrpc.com/connect"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/statblock"
)

// The damage figure an attack of a stat block rolls (#1034, statblock.InForce), and what a hit with no damage is
// followed by. Every road to an attack comes through the attack's flow, so the figure goes with every roll of it.

// checkFigure reads the figure the master asks for and keeps it with the choices the attacker has.
func (f *attackFlow) checkFigure(context.Context) error {
	f.chosen = f.attacker.AttackFigures
	if f.req.Figure == nil {
		return nil
	}
	if !viewerOf(f.m).mayGoPast() {
		return connect.NewError(connect.CodePermissionDenied, errors.New("the master chooses the damage figure"))
	}
	var ok bool
	if f.chosen, ok = statblock.Choose(f.plan, f.attack, f.chosen, f.req.GetFigure()); !ok {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("figure is not one the attack has to choose"))
	}
	return nil
}

// applyFigure gives the attack the dice of the figure in force.
func (f *attackFlow) applyFigure() {
	dist, both := distanceFt(f.attacker, f.coverTarget)
	f.attack, f.figure = statblock.InForce(f.plan, f.attack, statblock.State{
		Chosen: f.chosen, HalfHP: halfHitPoints(f.attacker),
		AtRange: both && !isTheatre(f.c.enc) && !f.call.opportunity() && statblock.AtRange(f.attack, int(dist)),
	})
}

// keepFigure keeps the choice the roll used, hit or miss, and notes what it was for the undo.
func (f *attackFlow) keepFigure(ctx context.Context) error {
	before := f.attacker.AttackFigures
	if slices.Equal(before, f.chosen) {
		return nil
	}
	if before == nil {
		before = []string{}
	}
	if err := f.c.q.SetCombatantAttackFigures(ctx, playdb.SetCombatantAttackFiguresParams{ID: f.attacker.ID, AttackFigures: f.chosen}); err != nil {
		return fmt.Errorf("keep the damage figure: %w", err)
	}
	f.out.made.FiguresBefore = &before
	return nil
}

// followHit is a hit that opens no damage: the rider the attack's plan has is offered on the hit itself, and the hit
// marks a melee hit as any other.
func (f *attackFlow) followHit(ctx context.Context) error {
	if creatureRiderOf(f.plan) && f.attacker.Side != f.target.Side {
		row, err := f.c.q.InsertHitRider(ctx, playdb.InsertHitRiderParams{
			EncounterID: f.c.enc.ID, AttackerID: f.attacker.ID, TargetID: f.target.ID, Kind: riderCreature, Round: f.c.enc.Round,
			CreatedAt: f.c.now, ActionKey: &f.plan.Key,
		})
		if err != nil {
			return fmt.Errorf("offer the creature's rider: %w", err)
		}
		f.out.made.RiderID = row.ID
	}
	return markMeleeHit(ctx, f.c, f.attacker, f.attack, &f.out.made)
}

// storedFigure is the kind of a pending damage's figure as its column keeps it: NULL for the first one.
func storedFigure(kind string) *string {
	if kind == "" {
		return nil
	}
	return &kind
}
