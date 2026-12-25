package play

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"uuid"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dice"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/platform/logging"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// hitDieEvent is the payload of a hit_dice_spent event: the die, the face
// rolled, the Constitution modifier and what the character regained.
type hitDieEvent struct {
	Faces    int32 `json:"faces"`
	Face     int32 `json:"face"`
	Modifier int32 `json:"modifier,omitempty"`
	Healed   int32 `json:"healed"`
	Physical bool  `json:"physical,omitempty"`
	// SongSides and SongFace are the extra die of a bard's Song of Rest and the face
	// rolled; both are absent when no song applied. Healed counts it.
	SongSides int32 `json:"song_sides,omitempty"`
	SongFace  int32 `json:"song_face,omitempty"`
}

// atEndOfShortRest says whether a short rest has just ended in the session: its latest rest is a short one and no combat
// has begun since it. A combat in setup, which the players do not see, and the passing of game time do not end it.
func atEndOfShortRest(ctx context.Context, q *playdb.Queries, sessionID string) (bool, error) {
	at, err := q.IsAtEndOfShortRest(ctx, sessionID)
	if err != nil {
		return false, fmt.Errorf("read the latest rest: %w", err)
	}
	return at, nil
}

// mustEndShortRest refuses a hit die outside the end of a short rest (SRD 5.1, "Short Rest").
func mustEndShortRest(ctx context.Context, q *playdb.Queries, sessionID string) error {
	at, err := atEndOfShortRest(ctx, q, sessionID)
	if err != nil || at {
		return err
	}
	return resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_NO_SHORT_REST, "hit dice are spent at the end of a short rest")
}

// mustBeHurt refuses a hit die for a character at its hit point maximum: it heals the character's own hit points, in a
// beast form too.
func (s *Service) mustBeHurt(ctx context.Context, tx pgx.Tx, campaignID, characterID string) error {
	current, err := s.vitals.GetVitalsTx(ctx, tx, campaignID, characterID)
	if err != nil {
		return err
	}
	if current.GetHitPointsCurrent() >= current.GetHitPointsMax() {
		return resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_HIT_POINTS_FULL, "the character is at its hit point maximum")
	}
	return nil
}

// hitDieRequest reads the size of the die to spend and how its face is given: rolled in the
// app or typed from a real die.
func hitDieRequest(req *playv1.SpendHitDiceRequest) (faces int, in rollInput, err error) {
	faces = int(req.GetFaces())
	if faces < 1 || faces > maxHitDie {
		return 0, in, connect.NewError(connect.CodeInvalidArgument, errors.New("faces must be the size of one of the character's hit dice"))
	}
	switch roll := req.GetRoll().(type) {
	case *playv1.SpendHitDiceRequest_RollInApp:
		if !roll.RollInApp {
			return 0, in, connect.NewError(connect.CodeInvalidArgument, errors.New("roll_in_app must be true"))
		}
		in.inApp = true
	case *playv1.SpendHitDiceRequest_TypedFace:
		in.typed = int(roll.TypedFace)
		if in.typed < 1 || in.typed > faces {
			return 0, in, connect.NewError(connect.CodeInvalidArgument, errors.New("typed_face must be a face of the die"))
		}
	default:
		return 0, in, connect.NewError(connect.CodeInvalidArgument, errors.New("set roll_in_app or typed_face"))
	}
	return faces, in, nil
}

// hitDiceCall is what SpendHitDice reads from its request before the transaction.
type hitDiceCall struct {
	m         authz.Membership
	charText  string
	keyText   string
	hash      *string
	faces     int
	in        rollInput
	typedSong int
}

// hitDiceRun is what the transaction of SpendHitDice leaves for after the commit.
type hitDiceRun struct {
	ev       hitDieEvent
	after    *playv1.CharacterVitals
	repeated bool
}

// readHitDiceCall reads and checks the request. The refusals come in the order of the checks below.
func readHitDiceCall(ctx context.Context, req *playv1.SpendHitDiceRequest) (hitDiceCall, error) {
	m, err := authz.RequireCampaignMember(ctx, req.GetCampaignId())
	if err != nil {
		return hitDiceCall{}, err
	}
	characterID, err := uuid.Parse(req.GetCharacterId())
	if err != nil {
		return hitDiceCall{}, connect.NewError(connect.CodeNotFound, errors.New("character not found"))
	}
	key, err := uuid.Parse(req.GetIdempotencyKey())
	if err != nil {
		return hitDiceCall{}, connect.NewError(connect.CodeInvalidArgument, errors.New("idempotency_key must be a UUID"))
	}
	faces, in, err := hitDieRequest(req)
	if err != nil {
		return hitDiceCall{}, err
	}
	return hitDiceCall{
		m: m, charText: characterID.String(), keyText: key.String(), hash: idem.Hash(req),
		faces: faces, in: in, typedSong: int(req.GetTypedSongFace()),
	}, nil
}

// SpendHitDice implements playv1connect.ResourceServiceHandler: a player spends one
// hit die at the end of a short rest.
func (s *Service) SpendHitDice(
	ctx context.Context,
	req *connect.Request[playv1.SpendHitDiceRequest],
) (*connect.Response[playv1.SpendHitDiceResponse], error) {
	call, err := readHitDiceCall(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	var run hitDiceRun
	err = s.txOpen(ctx, call.m.CampaignID, func(tx pgx.Tx, h *hints, session playdb.GameSession) error {
		run = hitDiceRun{} // a retry starts over
		return s.spendHitDiceTx(ctx, tx, h, session, call, &run)
	})
	if err != nil {
		return nil, s.dbError(ctx, "spend a hit die", err)
	}
	if run.repeated {
		current, err := s.vitals.GetVitals(ctx, call.m.CampaignID, call.charText)
		if err != nil {
			return nil, s.dbError(ctx, "get vitals", err)
		}
		return connect.NewResponse(spendResponse(current, run.ev)), nil
	}
	logging.Event(ctx, s.logger, "hit_dice.spent", slog.String("character_id", call.charText), slog.Int("faces", call.faces))
	return connect.NewResponse(spendResponse(run.after, run.ev)), nil
}

// spendHitDiceTx is the transaction of SpendHitDice (the session is locked): the retry (its author only), who may, when, roll, spend, write, and tell the vitals.
func (s *Service) spendHitDiceTx(ctx context.Context, tx pgx.Tx, h *hints, session playdb.GameSession, call hitDiceCall, run *hitDiceRun) error {
	q := s.queries.WithTx(tx)
	done, again, err := eventByKey(ctx, q, session.ID, call.keyText, eventHitDiceSpent, call.hash)
	if err != nil {
		return err
	}
	if again {
		if err := keyAuthorOnly(done, call.m.UserID); err != nil {
			return err
		}
		run.repeated = true
		return s.tellCharacterAgain(h, call.m.CampaignID, call.charText, replayCharacterEvent(done, call.charText, "hit die", &run.ev))
	}
	if err := s.requireCharacterOwnerOrMaster(ctx, tx, call.m, call.charText); err != nil {
		return err
	}
	if err := activeCombatBlocks(ctx, q, session.ID); err != nil {
		return err
	}
	if err := mustEndShortRest(ctx, q, session.ID); err != nil {
		return err
	}
	if err := s.mustRollThisWay(ctx, tx, call.m, call.in); err != nil {
		return err
	}
	if err := s.mustBeHurt(ctx, tx, call.m.CampaignID, call.charText); err != nil {
		return err
	}
	if err := s.spendHitDieRolled(ctx, tx, q, session.ID, call, run); err != nil {
		return err
	}
	if err := s.appendKeyedEvent(ctx, q, keyedEvent{
		sessionID: session.ID, kind: eventHitDiceSpent, userID: call.m.UserID, characterID: &call.charText, key: call.keyText, hash: call.hash,
	}, run.ev); err != nil {
		return err
	}
	h.tell(call.m.CampaignID, vitalsHint(run.after))
	return nil
}

// spendHitDieRolled rolls the die (or takes the typed face), asks for the Song of Rest's
// die, spends the hit die and fills the event of the run.
func (s *Service) spendHitDieRolled(ctx context.Context, tx pgx.Tx, q *playdb.Queries, sessionID string, call hitDiceCall, run *hitDiceRun) error {
	face := call.in.typed
	if call.in.inApp {
		rolled, err := dice.Roll(s.roller, dice.Expr{Count: 1, Sides: call.faces})
		if err != nil {
			return fmt.Errorf("roll the hit die: %w", err)
		}
		face = rolled.Faces[0]
	}
	songSides, songFace, err := s.songOfRestDie(ctx, tx, q, sessionID, call.m.CampaignID, call.charText, call.in, call.typedSong)
	if err != nil {
		return err
	}
	before, afterVitals, conMod, healed, err := s.vitals.SpendHitDie(ctx, tx, call.m.CampaignID, call.charText, call.faces, face, songFace)
	if err != nil {
		return resourceError(err)
	}
	// A character that gets up while a fight is being prepared has no death save counted there either.
	if err := s.followKeptCounts(ctx, q, tx, sessionID, call.charText, before, afterVitals); err != nil {
		return err
	}
	run.after = afterVitals
	run.ev = hitDieEvent{
		Faces: clamp32(call.faces, 1, maxHitDie), Face: clamp32(face, 1, maxHitDie), Modifier: clamp32(conMod, -maxHitDie, maxHitDie),
		Healed: clamp32(healed, 0, 1<<20), Physical: !call.in.inApp,
		SongSides: clamp32(songSides, 0, maxHitDie), SongFace: clamp32(songFace, 0, maxHitDie),
	}
	return nil
}

// songOfRestDie says whether a bard's Song of Rest gives the character an extra die with
// the hit die it spends now (SRD 5.1, Bard 2): the latest rest of the session is a short
// rest, a bard of the party with at least 1 hit point has the feature (the party hears
// it, the bard included), and the character has not had the extra die since that rest.
// It returns the die's size and its face (rolled here for an app roll, the typed face for
// a typed one), or 0 and 0 when no song applies. A typed roll without the song's face is
// refused with SONG_OF_REST_FACE_NEEDED.
func (s *Service) songOfRestDie(ctx context.Context, tx pgx.Tx, q *playdb.Queries, sessionID, campaignID, characterID string, in rollInput, typedFace int) (sides, face int, err error) {
	kind, err := q.GetLatestRestKindInSession(ctx, sessionID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && kind != rules.RestShort) {
		return 0, 0, nil // outside a short rest there is no song to rest to
	}
	if err != nil {
		return 0, 0, fmt.Errorf("read the latest rest: %w", err)
	}
	if sides, err = s.vitals.SongOfRest(ctx, tx, campaignID); err != nil || sides == 0 {
		return 0, 0, err
	}
	sung, err := q.HasSongOfRestSinceLatestRest(ctx, playdb.HasSongOfRestSinceLatestRestParams{GameSessionID: sessionID, CharacterID: &characterID})
	if err != nil {
		return 0, 0, fmt.Errorf("read the song of rest: %w", err)
	}
	if sung {
		return 0, 0, nil // once for each rest
	}
	if in.inApp {
		rolled, err := dice.Roll(s.roller, dice.Expr{Count: 1, Sides: sides})
		if err != nil {
			return 0, 0, fmt.Errorf("roll the song of rest die: %w", err)
		}
		return sides, rolled.Faces[0], nil
	}
	switch {
	case typedFace == 0:
		return 0, 0, resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_SONG_OF_REST_FACE_NEEDED,
			"the party hears a Song of Rest: type the face of its die too", func(b *playv1.ResourceBlocked) { b.Needed = clamp32(sides, 0, maxHitDie) })
	case typedFace < 1 || typedFace > sides:
		return 0, 0, connect.NewError(connect.CodeInvalidArgument, errors.New("typed_song_face must be a face of the song's die"))
	}
	return sides, typedFace, nil
}

// maxHitDie is the largest hit die there is (the d12), a bound for the faces a request names.
const maxHitDie = 12

func spendResponse(v *playv1.CharacterVitals, ev hitDieEvent) *playv1.SpendHitDiceResponse {
	return &playv1.SpendHitDiceResponse{
		Vitals: v, Face: ev.Face, ConstitutionModifier: ev.Modifier, Healed: ev.Healed,
		SongOfRestSides: ev.SongSides, SongOfRestFace: ev.SongFace,
	}
}
