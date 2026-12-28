package play

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/db"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/platform/logging"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/shaping"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// restEvent is the payload of a rest_taken event: the kind and the characters the
// rest changed. IDs only (docs/privacy.md).
type restEvent struct {
	Kind       string   `json:"kind"`
	Characters []string `json:"character_ids,omitempty"`
	// DawnCharacters are the owners of the items the dawn of a long rest recharged, whom the retry tells as the first call
	// did; absent in a rest without the dawn and in the events stored before it existed.
	DawnCharacters []string `json:"dawn_character_ids,omitempty"`
	// PrepareOpened are the characters the rest did not change but whose window to prepare spells it opened, whom the
	// retry tells as the first call did; absent when there are none and in the events stored before it existed.
	PrepareOpened []string `json:"prepare_opened_character_ids,omitempty"`
}

// GetRestPreview implements playv1connect.ResourceServiceHandler.
func (s *Service) GetRestPreview(
	ctx context.Context,
	req *connect.Request[playv1.GetRestPreviewRequest],
) (*connect.Response[playv1.GetRestPreviewResponse], error) {
	m, err := authz.RequireCampaignRole(ctx, req.Msg.GetCampaignId(), authz.RoleMaster)
	if err != nil {
		return nil, err
	}
	if _, err := shaping.RestKindName(req.Msg.GetKind()); err != nil {
		return nil, err
	}
	res := &playv1.GetRestPreviewResponse{}
	err = db.ReadTx(ctx, s.pool, func(tx pgx.Tx) error {
		*res = playv1.GetRestPreviewResponse{}
		q := s.queries.WithTx(tx)
		session, err := openSessionWith(ctx, q, m.CampaignID)
		if err != nil {
			return err
		}
		if res.Characters, err = s.vitals.PreviewRest(ctx, tx, m.CampaignID, req.Msg.GetKind()); err != nil {
			return err
		}
		if res.NpcsBack, err = s.restNPCsBack(ctx, tx, m.CampaignID, req.Msg.GetKind()); err != nil {
			return err
		}
		if req.Msg.GetKind() == playv1.RestKind_REST_KIND_LONG {
			if res.LongRestAlreadyTaken, err = q.HasLongRestInSession(ctx, session.ID); err != nil {
				return fmt.Errorf("find the long rest of the session: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, s.dbError(ctx, "preview a rest", err)
	}
	return connect.NewResponse(res), nil
}

// restNPCsBack names the NPCs of the campaign that this rest gives their kept uses back to (the master's preview). The roster
// keeps the ones of this campaign and gives their names: the characters are its own.
func (s *Service) restNPCsBack(ctx context.Context, tx pgx.Tx, campaignID string, kind playv1.RestKind) ([]*playv1.RestNPCBack, error) {
	ids, err := s.queries.WithTx(tx).ListNPCsGivingBackToRest(ctx, kind == playv1.RestKind_REST_KIND_LONG)
	if err != nil {
		return nil, fmt.Errorf("find the NPCs the rest gives uses back to: %w", err)
	}
	if len(ids) == 0 {
		return []*playv1.RestNPCBack{}, nil
	}
	found, err := s.roster.SessionCharacters(ctx, tx, campaignID, ids)
	if err != nil {
		return nil, fmt.Errorf("name the NPCs the rest gives uses back to: %w", err)
	}
	slices.SortFunc(found, func(a, b link.Character) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
	})
	out := make([]*playv1.RestNPCBack, 0, len(found))
	for _, c := range found {
		if !c.Player {
			out = append(out, &playv1.RestNPCBack{CharacterId: c.ID, Name: c.Name})
		}
	}
	return out, nil
}

// restCall is what TakeRest reads from its request before the transaction.
type restCall struct {
	m       authz.Membership
	kind    string
	keyText string
	hash    *string
	msg     *playv1.TakeRestRequest
}

// restRun is what the transaction of TakeRest leaves for after the commit.
type restRun struct {
	after       []*playv1.CharacterVitals
	repeated    []string
	touched     []playdb.Encounter
	spellVitals []*playv1.CharacterVitals
	opened      []string // the unchanged characters whose window to prepare spells the rest opened, to tell their vitals
}

// readRestCall reads and checks the request. The refusals come in the order of the checks below.
func readRestCall(ctx context.Context, msg *playv1.TakeRestRequest) (restCall, error) {
	m, err := authz.RequireCampaignRole(ctx, msg.GetCampaignId(), authz.RoleMaster)
	if err != nil {
		return restCall{}, err
	}
	kind, err := shaping.RestKindName(msg.GetKind())
	if err != nil {
		return restCall{}, err
	}
	key, err := parseKey(msg.GetIdempotencyKey())
	if err != nil {
		return restCall{}, err
	}
	return restCall{m: m, kind: kind, keyText: key, hash: idem.Hash(msg), msg: msg}, nil
}

// TakeRest implements playv1connect.ResourceServiceHandler: the master's short or
// long rest.
func (s *Service) TakeRest(
	ctx context.Context,
	req *connect.Request[playv1.TakeRestRequest],
) (*connect.Response[playv1.TakeRestResponse], error) {
	call, err := readRestCall(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	var run restRun
	err = s.txOpen(ctx, call.m.CampaignID, func(tx pgx.Tx, h *hints, session playdb.GameSession) error {
		run = restRun{} // a retry starts over
		return s.takeRestTx(ctx, tx, h, session, call, &run)
	})
	if err != nil {
		return nil, s.dbError(ctx, "take a rest", err)
	}
	if run.repeated != nil {
		return connect.NewResponse(s.repeatedRestAnswer(ctx, call.m.CampaignID, run.repeated)), nil
	}
	logging.Event(ctx, s.logger, "rest.taken", slog.String("kind", call.kind), slog.Int("characters", len(run.after)))
	return connect.NewResponse(&playv1.TakeRestResponse{Vitals: run.after}), nil
}

// takeRestTx is the transaction of TakeRest (the session is locked): retry, the keeper's rest, the spells
// and the clock, the combats that show the vitals, the event, and what it tells.
func (s *Service) takeRestTx(ctx context.Context, tx pgx.Tx, h *hints, session playdb.GameSession, call restCall, run *restRun) error {
	q := s.queries.WithTx(tx)
	done, again, err := eventByKey(ctx, q, session.ID, call.keyText, call.hash, eventRestTaken)
	if err != nil {
		return err
	}
	if again { // a retry of a rest already taken
		var ev restEvent
		if err := json.Unmarshal(done.Payload, &ev); err != nil {
			return fmt.Errorf("read the rest event: %w", err)
		}
		run.repeated = append([]string{}, ev.Characters...)
		return s.tellRestAgain(ctx, q, h, session.ID, call.m.CampaignID, run.repeated, ev.DawnCharacters, ev.PrepareOpened)
	}
	if err := activeCombatBlocks(ctx, q, session.ID); err != nil {
		return err
	}
	if _, run.after, run.opened, err = s.vitals.TakeRest(ctx, tx, call.m.CampaignID, call.msg); err != nil {
		return resourceError(err)
	}
	dawned, err := s.restDawn(ctx, tx, q, h, session, call)
	if err != nil {
		return err
	}
	if err := restNPCUses(ctx, q, call); err != nil {
		return err
	}
	if err := s.restEndsSpells(ctx, tx, q, h, session, call, run); err != nil {
		return err
	}
	ids, err := s.restTouchCombats(ctx, q, session.ID, run)
	if err != nil {
		return err
	}
	if err := s.appendKeyedEvent(ctx, q, keyedEvent{
		sessionID: session.ID, kind: eventRestTaken, userID: call.m.UserID, key: call.keyText, hash: call.hash,
	}, restEvent{Kind: call.kind, Characters: ids, DawnCharacters: dawned, PrepareOpened: run.opened}); err != nil {
		return err
	}
	s.tellRest(h, call.m.CampaignID, *run)
	return nil
}

// restDawn gives the items their dawn when a long rest asks for it (a short rest ignores it) and returns the characters
// whose items regained charges, each once.
func (s *Service) restDawn(ctx context.Context, tx pgx.Tx, q *playdb.Queries, h *hints, session playdb.GameSession, call restCall) ([]string, error) {
	if call.kind != rules.RestLong || !call.msg.GetRestoreDawn() {
		return nil, nil
	}
	items, err := s.restoreDawn(ctx, tx, q, h, session, call.m.UserID, call.m.CampaignID)
	if err != nil {
		return nil, err
	}
	var owners []string
	for _, it := range items {
		if !slices.Contains(owners, it.CharacterID) {
			owners = append(owners, it.CharacterID)
		}
	}
	return owners, nil
}

// restNPCUses gives the hand-made NPCs what the rest returns: a long rest their spell slots, uses a day and Legendary
// Resistance, and a short or long rest the actions that recharge after a rest. A combat in setup holds a copy of it, cleared first.
func restNPCUses(ctx context.Context, q *playdb.Queries, call restCall) error {
	if call.kind == rules.RestLong {
		if err := q.ClearSetupCombatantsSpellUse(ctx, &call.m.CampaignID); err != nil {
			return fmt.Errorf("clear the NPCs' spell use in a combat in setup: %w", err)
		}
		if err := q.ResetNPCSpellUseOfCampaign(ctx, &call.m.CampaignID); err != nil {
			return fmt.Errorf("give the NPCs' spell use back: %w", err)
		}
		return nil
	}
	if err := q.ClearSetupCombatantsRestUses(ctx, &call.m.CampaignID); err != nil {
		return fmt.Errorf("clear the NPCs' rest uses in a combat in setup: %w", err)
	}
	if err := q.ResetNPCRestUsesOfCampaign(ctx, &call.m.CampaignID); err != nil {
		return fmt.Errorf("give the NPCs' rest uses back: %w", err)
	}
	if err := q.DeleteEmptyNPCSpellUseOfCampaign(ctx, &call.m.CampaignID); err != nil {
		return fmt.Errorf("drop the NPCs' empty rows: %w", err)
	}
	return nil
}

// restEndsSpells ends the spells that last end with the rest when their whole duration fits it (SRD 5.1, "Resting"):
// 8 hours or less at a long rest, an hour or less at a short one. The same transaction, so a rest never leaves a spell
// running that it ended on the vitals. The rest is game time passing too: what had a clock loses the hour or the eight hours.
func (s *Service) restEndsSpells(ctx context.Context, tx pgx.Tx, q *playdb.Queries, h *hints, session playdb.GameSession, call restCall, run *restRun) error {
	minutes := rules.ShortRestMinutes
	if call.kind == rules.RestLong {
		minutes = rules.LongRestMinutes
	}
	ct, err := s.openTx(ctx, combatTx{tx: tx, q: q, session: session, now: s.now(), kind: eventRestTaken, actorUserID: call.m.UserID, svc: s, master: true, hints: h})
	if err != nil {
		return err
	}
	if _, run.spellVitals, err = s.endSpellsAtRest(ctx, ct, minutes); err != nil {
		return err
	}
	if call.kind == rules.RestLong {
		if err := s.endLongRestEffects(ctx, ct); err != nil {
			return err
		}
	}
	if err := s.advanceGameTime(ctx, ct, clamp32(minutes*secondsPerMinute, 0, 1<<30)); err != nil {
		return err
	}
	// With a combat open, a character that left it may be held by a caster that fights on.
	if _, err := q.GetOpenEncounter(ctx, session.ID); errors.Is(err, pgx.ErrNoRows) {
		if err := s.endUnheldConcentrations(ctx, ct); err != nil {
			return err
		}
	} else if err != nil {
		return fmt.Errorf("find the open encounter: %w", err)
	}
	run.spellVitals = append(run.spellVitals, ct.told...)
	return nil
}

// restTouchCombats touches the combat that shows each changed character's state from the
// vitals (one in setup), once for each combat, and returns the characters' IDs.
func (s *Service) restTouchCombats(ctx context.Context, q *playdb.Queries, sessionID string, run *restRun) ([]string, error) {
	ids := make([]string, 0, len(run.after))
	for _, v := range run.after {
		ids = append(ids, v.GetCharacterId())
		enc, err := s.touchCombatOf(ctx, q, sessionID, v.GetCharacterId(), nil)
		if err != nil {
			return nil, err
		}
		if enc != nil && !slices.ContainsFunc(run.touched, func(e playdb.Encounter) bool { return e.ID == enc.ID }) {
			run.touched = append(run.touched, *enc)
		}
	}
	return ids, nil
}

// repeatedRestAnswer answers a retry: nothing changed and nothing goes out, so it is the
// vitals as they are now.
func (s *Service) repeatedRestAnswer(ctx context.Context, campaignID string, characterIDs []string) *playv1.TakeRestResponse {
	res := &playv1.TakeRestResponse{}
	for _, id := range characterIDs {
		if v, err := s.vitals.GetVitals(ctx, campaignID, id); err == nil {
			res.Vitals = append(res.Vitals, v)
		}
	}
	return res
}

// tellRest collects what the rest changed, for the streams once it is committed. The rest writes an event and moves the
// game's clock, so the session's number moves whatever else it tells.
func (s *Service) tellRest(h *hints, campaignID string, run restRun) {
	h.touch()
	s.tellVitalsAfter(h, campaignID, run.opened...)
	for _, v := range slices.Concat(run.after, run.spellVitals) {
		if v != nil {
			h.tell(campaignID, vitalsHint(v))
		}
	}
	for _, enc := range run.touched {
		s.tellEncounterRowAfter(h, campaignID, enc)
	}
}

// tellRestAgain fills h for a rest whose key was found stored, with what the first call would have told, worked out from the
// stored event: the vitals, as they stand, of the characters it changed, of the owners of the items its dawn recharged and of
// those whose window to prepare it opened; the casts to the master only (a rest ends spells; whether the players were told is
// not kept); and the open combat when one of the characters it changed is a player's combatant in it, which shows the vitals.
// Nothing was written, so h only replays.
func (s *Service) tellRestAgain(ctx context.Context, q *playdb.Queries, h *hints, sessionID, campaignID string, characterIDs, dawned, prepared []string) error {
	h.replay()
	told := slices.Clone(characterIDs)
	for _, id := range slices.Concat(dawned, prepared) {
		if !slices.Contains(told, id) {
			told = append(told, id)
		}
	}
	s.tellVitalsAfter(h, campaignID, told...)
	h.tell(campaignID, castsChangedEvent(true))
	enc, cs, found, err := openCombatants(ctx, q, sessionID)
	if err != nil {
		return err
	}
	if found && slices.ContainsFunc(characterIDs, func(id string) bool { return playerFightsIn(cs, id) }) {
		s.tellEncounterRowAfter(h, campaignID, enc)
	}
	return nil
}
