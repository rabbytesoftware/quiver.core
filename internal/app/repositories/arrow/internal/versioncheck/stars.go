package versioncheck

import (
	"context"
	"errors"
	"log/slog"
	"time"

	asynxModels "github.com/char2cs/asynx/models"

	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
)

const defaultStarTTL = 24 * time.Hour

func (c *versionCheck) checkStars(
	ctx context.Context,
	arrow domain.Arrow,
) {
	if ctx.Err() != nil || !c.starsAreDue(arrow.StarsCheckedAt) {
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
	stars, checkedAt := c.store.KnownStars(ctx, arrow.Namespace)
	if !c.starsAreDue(checkedAt) {
		c.recordStars(ctx, rows, stars, checkedAt)
		return
	}
	asked, isAnswered := c.askStars(ctx, domain.Namespace(arrow.Namespace.GetQUID()), stars)
	if !isAnswered {
		return
	}
	c.recordStars(context.WithoutCancel(ctx), rows, asked, c.clock())
}

func (c *versionCheck) askStars(
	ctx context.Context,
	repository domain.Namespace,
	known *int,
) (stars *int, isAnswered bool) {
	metadata, err := c.manifold.RepoMetadata(ctx, repository)
	if err != nil {
		slog.DebugContext(ctx, "arrow star check: no answer", "repository", repository, "err", err)
		return known, !errors.Is(ctx.Err(), context.Canceled) && !namesAWait(err)
	}
	if metadata.Stars == nil {
		return known, true
	}
	return metadata.Stars, true
}

func namesAWait(
	err error,
) bool {
	var limited *provider.RateLimitedError
	return errors.As(err, &limited) && limited.RetryAfter > 0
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

func (c *versionCheck) starsAreDue(
	checkedAt time.Time,
) bool {
	return c.clock().Sub(checkedAt) >= starTTL()
}

func starTTL() time.Duration {
	ttl, err := time.ParseDuration(config.GetArrows().StarTTL)
	if err != nil || ttl <= 0 {
		return defaultStarTTL
	}
	return ttl
}
