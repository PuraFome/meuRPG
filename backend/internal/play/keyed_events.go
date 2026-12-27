package play

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// eventByKey finds the event a change with this key wrote and checks that the key
// is not being reused for another change: one of the kinds it may write, the same
// request. It says repeated for a retry. An event of another kind or request is `invalid_argument`.
func eventByKey(ctx context.Context, q *playdb.Queries, sessionID, key string, hash *string, kinds ...string) (done playdb.GetSessionEventByIdempotencyKeyRow, repeated bool, err error) {
	done, err = q.GetSessionEventByIdempotencyKey(ctx, playdb.GetSessionEventByIdempotencyKeyParams{GameSessionID: sessionID, IdempotencyKey: &key})
	switch {
	case err == nil:
		if !slices.Contains(kinds, done.Kind) || hashDiffers(done.IdempotencyHash, hash) {
			return done, false, errKeyReused()
		}
		return done, true, nil
	case errors.Is(err, pgx.ErrNoRows):
		return done, false, nil
	}
	return done, false, fmt.Errorf("find the event of this idempotency key: %w", err)
}

// replayCharacterEvent reads the event a retry finds, which must be about the same
// character; what names the event in the error of a payload that cannot be read.
func replayCharacterEvent(done playdb.GetSessionEventByIdempotencyKeyRow, characterID, what string, into any) error {
	if done.CharacterID == nil || *done.CharacterID != characterID {
		return errKeyReused()
	}
	if err := json.Unmarshal(done.Payload, into); err != nil {
		return fmt.Errorf("read the %s event: %w", what, err)
	}
	return nil
}

// keyedEvent says whose session event a handler writes, under which key.
type keyedEvent struct {
	sessionID, kind, userID, key string
	characterID                  *string
	hash                         *string
	// encounterID ties the event to a combat, whose log and undo chain read it.
	encounterID *string
}

// appendKeyedEvent encodes the payload, numbers the event and inserts it.
func (s *Service) appendKeyedEvent(ctx context.Context, q *playdb.Queries, e keyedEvent, payload any) error {
	_, _, err := s.insertKeyedEvent(ctx, q, e, payload)
	return err
}

// insertKeyedEvent is appendKeyedEvent for a writer that answers with the event's id and time.
func (s *Service) insertKeyedEvent(ctx context.Context, q *playdb.Queries, e keyedEvent, payload any) (id string, at time.Time, err error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("encode the event payload: %w", err)
	}
	seq, err := q.NextSessionEventSeq(ctx, e.sessionID)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("next event number: %w", err)
	}
	at = s.now()
	var key *string // an event with no key is one a retry never looks for (the events a dawn writes for each item)
	if e.key != "" {
		key = &e.key
	}
	row, err := insertSessionEvent(ctx, q, playdb.InsertSessionEventParams{
		GameSessionID: e.sessionID, Seq: seq, Kind: e.kind, ActorUserID: &e.userID, CharacterID: e.characterID,
		Payload: body, IdempotencyKey: key, IdempotencyHash: e.hash, CreatedAt: at, EncounterID: e.encounterID,
	})
	if err != nil {
		return "", time.Time{}, fmt.Errorf("insert session event: %w", err)
	}
	return row.ID, at, nil
}
