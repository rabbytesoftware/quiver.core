package starcheck

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

const (
	defaultStarTTL = 24 * time.Hour
	checkTimeout   = 30 * time.Second
	stopTimeout    = 5 * time.Second
)

type StarCheck interface {
	KnownStars(
		ctx context.Context,
		ns domain.Namespace,
	) (stars *int, checkedAt time.Time)
	CheckStars(
		ctx context.Context,
		arrow domain.Arrow,
	)
	StopCheckingStars(
		ctx context.Context,
	)
}

type starCheck struct {
	store    arrowstore.Store
	axArrow  asynx.Asynx[domain.Arrow]
	vault    vault.Vault
	manifold manifold.Manifold
	clock    func() time.Time
	claims   *claims
}

func New(
	store arrowstore.Store,
	axArrow asynx.Asynx[domain.Arrow],
	v vault.Vault,
	m manifold.Manifold,
	clock func() time.Time,
) StarCheck {
	return &starCheck{
		store:    store,
		axArrow:  axArrow,
		vault:    v,
		manifold: m,
		clock:    clock,
		claims:   newClaims(),
	}
}

func (c *starCheck) KnownStars(
	ctx context.Context,
	ns domain.Namespace,
) (stars *int, checkedAt time.Time) {
	return c.known(ctx, ns, c.rowsOf(ctx, ns.GetQUID()))
}

func (c *starCheck) CheckStars(
	ctx context.Context,
	arrow domain.Arrow,
) {
	if !c.isDue(arrow.StarsCheckedAt) || !c.isCatalogued(ctx, arrow.Namespace) {
		return
	}
	repository := arrow.Namespace.GetQUID()
	if !c.claims.take(repository) {
		return
	}

	checkCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), checkTimeout)
	go func() {
		defer c.claims.release(repository)
		defer cancel()
		c.check(checkCtx, domain.Namespace(repository))
	}()
}

func (c *starCheck) StopCheckingStars(
	ctx context.Context,
) {
	stopCtx, cancel := context.WithTimeout(ctx, stopTimeout)
	defer cancel()
	c.claims.stop(stopCtx)
}

func (c *starCheck) check(
	ctx context.Context,
	repository domain.Namespace,
) {
	rows := c.rowsOf(ctx, repository.GetQUID())
	if len(rows) == 0 {
		return
	}
	stars, checkedAt := c.known(ctx, repository, rows)
	if c.isDue(checkedAt) {
		stars, checkedAt = c.ask(ctx, repository, stars), c.clock()
	}
	for _, row := range rows {
		c.record(ctx, row, stars, checkedAt)
	}
}

func (c *starCheck) ask(
	ctx context.Context,
	repository domain.Namespace,
	known *int,
) *int {
	metadata, err := c.manifold.RepoMetadata(ctx, repository)
	if err != nil {
		slog.DebugContext(ctx, "arrow star check: no answer", "repository", repository, "err", err)
		return known
	}
	if metadata.Stars == nil {
		return known
	}
	return metadata.Stars
}

func (c *starCheck) record(
	ctx context.Context,
	row domain.Arrow,
	stars *int,
	checkedAt time.Time,
) {
	if !row.StarsCheckedAt.Before(checkedAt) {
		return
	}
	_, err := c.axArrow.SendWait(ctx, arrowcmds.RecordStars{
		Namespace: row.Namespace,
		Stars:     stars,
		CheckedAt: checkedAt,
	})
	if err != nil && !errors.Is(err, asynxModels.ErrValidation) {
		slog.WarnContext(ctx, "arrow star check: record", "ns", row.Namespace, "err", err)
	}
}

func (c *starCheck) known(
	ctx context.Context,
	ns domain.Namespace,
	rows []domain.Arrow,
) (stars *int, checkedAt time.Time) {
	latest := latestChecked(rows)
	if latest.Stars != nil {
		return latest.Stars, latest.StarsCheckedAt
	}
	return c.found(ctx, ns), latest.StarsCheckedAt
}

func (c *starCheck) found(
	ctx context.Context,
	ns domain.Namespace,
) *int {
	stars, err := c.vault.FindStars(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "arrow star check: read the index", "ns", ns, "err", err)
		return nil
	}
	return stars
}

func (c *starCheck) rowsOf(
	ctx context.Context,
	repository string,
) []domain.Arrow {
	views, err := c.store.List(ctx, nil)
	if err != nil {
		slog.WarnContext(ctx, "arrow star check: list the rows", "repository", repository, "err", err)
		return nil
	}
	return rowsAmong(views, repository)
}

func (c *starCheck) isCatalogued(
	ctx context.Context,
	ns domain.Namespace,
) bool {
	exists, err := c.axArrow.Exists(ctx, ns.String())
	return err == nil && exists
}

func (c *starCheck) isDue(
	checkedAt time.Time,
) bool {
	return c.clock().Sub(checkedAt) >= starTTL()
}

func latestChecked(
	rows []domain.Arrow,
) domain.Arrow {
	if len(rows) == 0 {
		return domain.Arrow{}
	}
	return slices.MaxFunc(rows, func(a, b domain.Arrow) int {
		return a.StarsCheckedAt.Compare(b.StarsCheckedAt)
	})
}

func rowsAmong(
	views []models.ArrowView,
	repository string,
) (rows []domain.Arrow) {
	for _, view := range views {
		rows = append(rows, metadataOf(view.Versions)...)
	}
	return slices.DeleteFunc(rows, func(row domain.Arrow) bool {
		return row.Namespace.GetQUID() != repository
	})
}

func metadataOf(
	versions []models.VersionView,
) []domain.Arrow {
	rows := make([]domain.Arrow, 0, len(versions))
	for _, version := range versions {
		rows = append(rows, version.Metadata)
	}
	return rows
}

func starTTL() time.Duration {
	ttl, err := time.ParseDuration(config.GetArrows().StarTTL)
	if err != nil || ttl <= 0 {
		return defaultStarTTL
	}
	return ttl
}
