package versioncheck

import (
	"context"
	"errors"
	"log/slog"
	"time"

	asynxModels "github.com/char2cs/asynx/models"

	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (c *versionCheck) checkStars(
	ctx context.Context,
	arrow domain.Arrow,
) {
	if ctx.Err() != nil {
		return
	}
	rows, err := c.store.ListRepository(ctx, arrow.Namespace)
	if err != nil {
		slog.WarnContext(ctx, "arrow star check: list the rows", "ns", arrow.Namespace, "err", err)
		return
	}
	if len(rows) == 0 {
		return
	}
	known, checkedAt := c.store.KnownStars(ctx, arrow.Namespace)
	stars, askedAt, err := c.manifold.Stars(ctx, arrow.Namespace, known, checkedAt)
	if err != nil {
		slog.DebugContext(ctx, "arrow star check: no answer", "ns", arrow.Namespace, "err", err)
		return
	}
	c.recordStars(context.WithoutCancel(ctx), rows, stars, askedAt)
}

func (c *versionCheck) recordStars(
	ctx context.Context,
	rows []domain.Arrow,
	stars *int,
	checkedAt time.Time,
) {
	for _, row := range rows {
		if !row.StarsCheckedAt.Before(checkedAt) {
			continue
		}
		c.recordRowStars(ctx, row.Namespace, stars, checkedAt)
	}
}

func (c *versionCheck) recordRowStars(
	ctx context.Context,
	ns domain.Namespace,
	stars *int,
	checkedAt time.Time,
) {
	_, err := c.axArrow.SendWait(ctx, arrowcmds.RecordStars{
		Namespace: ns,
		Stars:     stars,
		CheckedAt: checkedAt,
	})
	if err != nil && !errors.Is(err, asynxModels.ErrValidation) {
		slog.WarnContext(ctx, "arrow star check: record", "ns", ns, "err", err)
	}
}
