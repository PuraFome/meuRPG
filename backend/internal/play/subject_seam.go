package play

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/live"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/seam"
)

// subjectSeam is the play that a subject sees (seam.Play). It is unexported, so it adds to Service no exported way to open a transaction or to send.
type subjectSeam struct{ s *Service }

// subjectHints is the collector that a subject sees (seam.Hints).
type subjectHints struct{ h *hints }

var (
	_ seam.Play  = subjectSeam{}
	_ seam.Hints = subjectHints{}
)

func (p subjectSeam) Queries() *playdb.Queries { return p.s.queries }
func (p subjectSeam) Logger() *slog.Logger     { return p.s.logger }
func (p subjectSeam) Now() time.Time           { return p.s.now() }
func (p subjectSeam) Roster() seam.Roster      { return p.s.roster }
func (p subjectSeam) Images() seam.Images      { return p.s.maps }

func (p subjectSeam) TxOpen(ctx context.Context, campaignID string, fn func(pgx.Tx, seam.Hints, playdb.GameSession) error) error {
	return p.s.txOpen(ctx, campaignID, func(tx pgx.Tx, h *hints, session playdb.GameSession) error {
		return fn(tx, subjectHints{h}, session)
	})
}

func (p subjectSeam) TxOrNone(ctx context.Context, campaignID string, fn func(pgx.Tx, seam.Hints, string) error) error {
	return p.s.txOrNone(ctx, campaignID, func(tx pgx.Tx, h *hints, sessionID string) error {
		return fn(tx, subjectHints{h}, sessionID)
	})
}

func (p subjectSeam) Send(campaignID string, ev live.Event) int { return p.s.send(campaignID, ev) }

func (p subjectSeam) DBError(ctx context.Context, action string, err error) error {
	return p.s.dbError(ctx, action, err)
}

func (p subjectSeam) PrepareShownImage(ctx context.Context, campaignID string, imageID *string) (*playv1.ShownImage, seam.ShownCopy, *string, error) {
	return p.s.prepareShownImage(ctx, campaignID, imageID)
}

func (p subjectHints) Touch()                                     { p.h.touch() }
func (p subjectHints) Replay()                                    { p.h.replay() }
func (p subjectHints) After(fn func(context.Context, seam.SayFn)) { p.h.after(fn) }
