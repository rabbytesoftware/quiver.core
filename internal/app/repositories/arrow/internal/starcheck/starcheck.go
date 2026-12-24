package starcheck

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/core/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

const (
	defaultStarTTL = 24 * time.Hour
	askTimeout     = 30 * time.Second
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
	rows     Rows
	axArrow  asynx.Asynx[domain.Arrow]
	vault    vault.Vault
	manifold manifold.Manifold
	clock    func() time.Time
	claims   *claims
	checks   shutdown.Group
}

func New(
	rows Rows,
	axArrow asynx.Asynx[domain.Arrow],
	v vault.Vault,
	m manifold.Manifold,
	clock func() time.Time,
) StarCheck {
	return &starCheck{
		rows:     rows,
		axArrow:  axArrow,
		vault:    v,
		manifold: m,
		clock:    clock,
		claims:   newClaims(),
		checks:   shutdown.NewGroup(),
	}
}

func (c *starCheck) KnownStars(
	ctx context.Context,
	ns domain.Namespace,
) (stars *int, checkedAt time.Time) {
	return c.known(ctx, ns, c.rowsOf(ctx, ns))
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

	started := c.checks.Go(context.WithoutCancel(ctx), func(ctx context.Context) {
		defer c.claims.release(repository)
		c.check(ctx, domain.Namespace(repository))
	})
	if !started {
		c.claims.release(repository)
	}
}

func (c *starCheck) StopCheckingStars(
	ctx context.Context,
) {
	if err := c.checks.Stop(ctx); err != nil {
		slog.WarnContext(ctx, "arrow star check: still running", "err", err)
	}
}

func (c *starCheck) check(
	ctx context.Context,
	repository domain.Namespace,
) {
	rows := c.rowsOf(ctx, repository)
	if len(rows) == 0 {
		return
	}
	stars, checkedAt := c.known(ctx, repository, rows)
	if c.isDue(checkedAt) {
		stars, checkedAt = c.ask(ctx, repository, stars), c.clock()
	}
	if ctx.Err() != nil {
		return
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
	askCtx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	metadata, err := c.manifold.RepoMetadata(askCtx, repository)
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
	ns domain.Namespace,
) []domain.Arrow {
	rows, err := c.rows.ListRepository(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "arrow star check: list the rows", "ns", ns, "err", err)
		return nil
	}
	return rows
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

func starTTL() time.Duration {
	ttl, err := time.ParseDuration(config.GetArrows().StarTTL)
	if err != nil || ttl <= 0 {
		return defaultStarTTL
	}
	return ttl
}
