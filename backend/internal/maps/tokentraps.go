package maps

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/jackc/pgx/v5"
)

// The traps a move outside combat walks into (MR-035): a token stops on the first square of the area of
// an armed "Ao entrar na área" trap its character does not know, and the landing there fires it. Only
// where a landing would fire one: a map the players see, a grid, a player's character, and what the
// firer says (an open session, no combat on the map). A known trap is walked over; NPC tokens neither
// stop nor fire.

// trapsOnTheWay are the traps that can stop the move's tokens, read inside its transaction, under its locks.
func (s *Service) trapsOnTheWay(ctx context.Context, tx pgx.Tx, campaignID string, out moveOutcome) ([]moveTrap, error) {
	if s.firer == nil || !out.g.Valid() || !slices.ContainsFunc(out.chars, isPlayerCharacter) {
		return nil, nil
	}
	current, err := s.live.CurrentMapIn(ctx, tx, campaignID) // under the session's lock: the map the players see now
	if err != nil {
		return nil, fmt.Errorf("read the current map: %w", err)
	}
	if !playersSee(out.row.ID, out.row.RevealedAt, current) {
		return nil, nil
	}
	ready, err := s.firer.TrapsReady(ctx, tx, campaignID, out.row.ID)
	if err != nil {
		return nil, fmt.Errorf("read the traps a move stops at: %w", err)
	}
	traps := make([]moveTrap, 0, len(ready))
	for _, t := range ready {
		tr := moveTrap{area: t.Squares, stops: make([]bool, len(out.chars))}
		for i, c := range out.chars {
			tr.stops[i] = isPlayerCharacter(c) && !t.Knows(c.GetId())
		}
		traps = append(traps, tr)
	}
	return traps, nil
}

// landingOrder sorts the tokens that changed square for their landings: the ones a trap stopped come first,
// in the order they got there, so each trap fires for the token it stopped.
func landingOrder(steps []tokenStep, landed []int) []int {
	rank := func(i int) int {
		if steps[i].trapped {
			return steps[i].walked
		}
		return math.MaxInt
	}
	slices.SortStableFunc(landed, func(a, b int) int { return cmp.Compare(rank(a), rank(b)) })
	return landed
}
