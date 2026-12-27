package play

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// Rests and the hit dice (SRD 5.1, "Resting"): the master takes a short or a long
// rest for the party, and a player spends hit dice on a short rest. The numbers
// are the characters module's (RestKeeper); rests.go and hit_dice.go decide who may ask and
// when, write the history, and tell the streams.

// The kinds of session_events rows of the rests (session_event_kinds).
const (
	eventRestTaken    = "rest_taken"
	eventHitDiceSpent = "hit_dice_spent"
	// eventArcaneRecovery is the wizard's Arcane Recovery; eventNaturalRecovery the Land
	// druid's Natural Recovery (session_event_kinds).
	eventArcaneRecovery  = "arcane_recovery_used"
	eventNaturalRecovery = "natural_recovery_used"
)

// RestKeeper is what the characters module does for the rests and the resources
// that move points between a character's vitals. Like VitalsKeeper's methods, they
// take no caller and run inside the transaction they are given; the refusals
// that are rules are link's errors, which resourceError turns into the typed answer.
type RestKeeper interface {
	// KeptDeathSaves and SetKeptDeathSaves are the death save counts a character keeps with its vitals while it is
	// at 0 hit points (RN-03): zeros for none, and nothing kept for a character with hit points.
	KeptDeathSaves(ctx context.Context, tx pgx.Tx, characterID string) (successes, failures int32, err error)
	SetKeptDeathSaves(ctx context.Context, tx pgx.Tx, characterID string, successes, failures int32) error
	// PreviewRest says what a rest would give back to each living, active player
	// character of the campaign, writing nothing.
	PreviewRest(ctx context.Context, tx pgx.Tx, campaignID string, kind playv1.RestKind) ([]*playv1.RestPreview, error)
	// TakeRest gives the party what the rest gives back, and returns the vitals before
	// and after of the characters it changed, and the IDs of the others whose window to prepare spells it opened.
	TakeRest(ctx context.Context, tx pgx.Tx, campaignID string, req *playv1.TakeRestRequest) (before, after []*playv1.CharacterVitals, opened []string, err error)
	// SpendHitDie spends one hit die of the size and heals the face plus the
	// Constitution modifier (at least 0, up to the maximum).
	SpendHitDie(ctx context.Context, tx pgx.Tx, campaignID, characterID string, faces, face, extra int) (before, after *playv1.CharacterVitals, conMod, healed int, err error)
	// SongOfRest is the die of the Song of Rest the party hears (0: nobody sings).
	SongOfRest(ctx context.Context, tx pgx.Tx, campaignID string) (int, error)
	// UseSlotRecovery spends the use of the recovery (Arcane or Natural Recovery) and gives
	// back the expended slots (a map of spell level to count), and returns the vitals before
	// and after and the combined level recovered.
	UseSlotRecovery(ctx context.Context, tx pgx.Tx, campaignID, characterID string, rec rules.SlotRecovery, slots map[int]int) (before, after *playv1.CharacterVitals, levels int, err error)
	// UseTableSlotRecovery is the same for a table feature's slot_recovery effect, by the feature's key.
	UseTableSlotRecovery(ctx context.Context, tx pgx.Tx, campaignID, characterID, feature string, slots map[int]int) (before, after *playv1.CharacterVitals, levels int, err error)
	// CreateSpellSlot is Flexible Casting's creation of a slot; ConvertSpellSlot its
	// conversion into sorcery points.
	CreateSpellSlot(ctx context.Context, tx pgx.Tx, campaignID, characterID string, level int) (before, after *playv1.CharacterVitals, cost int, err error)
	ConvertSpellSlot(ctx context.Context, tx pgx.Tx, campaignID, characterID string, level int) (before, after *playv1.CharacterVitals, gain int, err error)
	// UndoCreateSpellSlot and UndoConvertSpellSlot take them back (the master's undo).
	UndoCreateSpellSlot(ctx context.Context, tx pgx.Tx, campaignID, characterID string, level, cost int) (*playv1.CharacterVitals, error)
	UndoConvertSpellSlot(ctx context.Context, tx pgx.Tx, campaignID, characterID string, level, gain int) (*playv1.CharacterVitals, error)
	// GiveSpellSlot adds a free slot of the level until the next long rest (a table action
	// that turns uses into a slot), SpendSpellSlot expends a free one (a table action that
	// heals by it); the Undo ones take them back.
	GiveSpellSlot(ctx context.Context, tx pgx.Tx, campaignID, characterID string, level int) (*playv1.CharacterVitals, error)
	UndoGiveSpellSlot(ctx context.Context, tx pgx.Tx, campaignID, characterID string, level int) (*playv1.CharacterVitals, error)
	SpendSpellSlot(ctx context.Context, tx pgx.Tx, campaignID, characterID string, level int) (*playv1.CharacterVitals, error)
	// FreeSpellSlot is SpendSpellSlot's refusal alone, with nothing written.
	FreeSpellSlot(ctx context.Context, tx pgx.Tx, campaignID, characterID string, level int) error
	UndoSpendSpellSlot(ctx context.Context, tx pgx.Tx, campaignID, characterID string, level int) (*playv1.CharacterVitals, error)
}

// blockedError is a failed_precondition with the words msg and the detail that tells the app why, when there is one. The caller
// builds the detail from a literal of its message, so archtest can read its type.
func blockedError(msg string, detail *connect.ErrorDetail) error {
	err := connect.NewError(connect.CodeFailedPrecondition, errors.New(msg))
	if detail != nil {
		err.AddDetail(detail)
	}
	return err
}

// resourceBlocked is the failed_precondition of a rule's refusal, with the
// ResourceBlocked detail that tells the app why.
func resourceBlocked(reason playv1.ResourceBlockedReason, msg string, edit ...func(*playv1.ResourceBlocked)) error {
	blocked := &playv1.ResourceBlocked{Reason: reason}
	for _, e := range edit {
		e(blocked)
	}
	detail, _ := connect.NewErrorDetail(blocked)
	return blockedError(msg, detail)
}

// resourceError turns a refusal of the characters module into the typed answer;
// any other error passes as it is.
func resourceError(err error) error {
	if err == nil {
		return nil
	}
	points := func(b *playv1.ResourceBlocked) {
		if pe, ok := errors.AsType[*link.PointsError](err); ok {
			b.Needed, b.Available = clamp32(pe.Needed, 0, 1<<20), clamp32(pe.Available, 0, 1<<20)
		}
	}
	switch {
	case errors.Is(err, link.ErrTargetDead):
		return errTargetDead()
	case errors.Is(err, link.ErrNoHitDiceLeft):
		return resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_NO_HIT_DICE_LEFT, "the character has no hit die of that size left")
	case errors.Is(err, link.ErrNotEnoughPoints):
		return resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_NOT_ENOUGH_POINTS, "there are not enough points", points)
	case errors.Is(err, link.ErrSlotLevelTooHigh):
		return resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_SLOT_LEVEL_TOO_HIGH, "the slot level is too high for the feature")
	case errors.Is(err, link.ErrNoFreeSlot):
		return resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_NO_FREE_SLOT, "there is no free spell slot of that level")
	case errors.Is(err, link.ErrPointsFull):
		return resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_SORCERY_POINTS_FULL, "the sorcerer has the most sorcery points already", points)
	case errors.Is(err, link.ErrPointsOver):
		return resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_SORCERY_POINTS_OVER, "the slot would take the sorcery points past the maximum", points)
	case errors.Is(err, link.ErrNoUsesLeft):
		return resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_NO_USES_LEFT, "the feature was used since the last long rest")
	case errors.Is(err, link.ErrSlotNotExpended):
		return resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_SLOT_NOT_EXPENDED, "there are not that many expended spell slots of that level")
	case errors.Is(err, link.ErrSlotRecoveryOver):
		return resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_OVER_ALLOWANCE, "the slots add up to more than the feature allows", points)
	case errors.Is(err, link.ErrNoResource):
		return resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_NOT_AVAILABLE, "the character does not have this feature")
	case errors.Is(err, link.ErrBadHitDiceChoice):
		return connect.NewError(connect.CodeInvalidArgument, errors.New("the hit dice are not the character's"))
	}
	return err
}

// activeCombatBlocks refuses with COMBAT_OPEN while a combat is running: a rest in
// the middle of a fight has no place in the turn order.
func activeCombatBlocks(ctx context.Context, q *playdb.Queries, sessionID string) error {
	enc, err := q.GetOpenEncounter(ctx, sessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find the open encounter: %w", err)
	}
	if enc.Status == statusActive {
		return resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_COMBAT_OPEN, "a combat is running: finish it before resting")
	}
	return nil
}

// publishVitalsOf tells the streams the new vitals of the characters.
func (s *Service) publishVitalsOf(ctx context.Context, campaignID string, vitals []*playv1.CharacterVitals) {
	s.tellVitalsOf(s.sayOf(ctx), campaignID, vitals)
}

// tellVitalsOf is publishVitalsOf through say: an after-commit step of Service.tx tells it with the session's number.
func (s *Service) tellVitalsOf(say sayFn, campaignID string, vitals []*playv1.CharacterVitals) {
	for _, v := range vitals {
		if v != nil {
			say(campaignID, vitalsHint(v))
		}
	}
}

// tellCharacterAgain fills h for the retry of a write of one character's vitals whose key was found stored (err is what reading
// the stored event answered): the vitals as they stand, to the master and the character's player, which the first call may have
// died before telling. Nothing was written, so h only replays.
func (s *Service) tellCharacterAgain(h *hints, campaignID, characterID string, err error) error {
	if err != nil {
		return err
	}
	h.replay()
	s.tellVitalsAfter(h, campaignID, characterID)
	return nil
}

// requireCharacterOwnerOrMaster refuses a member who is neither the master nor the
// character's player: another player's character is not theirs.
func (s *Service) requireCharacterOwnerOrMaster(ctx context.Context, tx pgx.Tx, m authz.Membership, characterID string) error {
	current, err := s.vitals.GetVitalsTx(ctx, tx, m.CampaignID, characterID)
	if err != nil {
		return err
	}
	if m.Role != authz.RoleMaster && (current.GetPlayerUserId() == "" || current.GetPlayerUserId() != m.UserID) {
		return connect.NewError(connect.CodePermissionDenied, errors.New("only the character's player or the master may do this"))
	}
	return nil
}
