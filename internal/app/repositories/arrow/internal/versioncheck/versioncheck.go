package versioncheck

import (
	"context"
	"log/slog"
	"time"

	"github.com/char2cs/asynx"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
)

const versionCheckTimeout = 30 * time.Second

type VersionCheck interface {
	CheckStale(
		ctx context.Context,
		arrow domain.Arrow,
		lastCheckedAt time.Time,
	)
	CheckVersionNow(
		ctx context.Context,
		ns domain.Namespace,
	)
	CheckInstalledVersions(
		ctx context.Context,
	)
}

type versionCheck struct {
	store    arrowstore.Store
	axArrow  asynx.Asynx[domain.Arrow]
	advance  advance.Advancer
	badge    Badge
	manifold manifold.Manifold
	clock    func() time.Time
}

func New(
	store arrowstore.Store,
	axArrow asynx.Asynx[domain.Arrow],
	advancer advance.Advancer,
	badge Badge,
	m manifold.Manifold,
	clock func() time.Time,
) VersionCheck {
	return &versionCheck{
		store:    store,
		axArrow:  axArrow,
		advance:  advancer,
		badge:    badge,
		manifold: m,
		clock:    clock,
	}
}

func (c *versionCheck) check(
	ctx context.Context,
	arrow domain.Arrow,
) {
	c.checkDrift(ctx, arrow)
	c.checkStars(ctx, arrow)
}

func (c *versionCheck) checkDrift(
	ctx context.Context,
	arrow domain.Arrow,
) {
	_, answered, err := c.advance.RecordAvailable(ctx, arrow.Namespace,
		func(
			current domain.Arrow,
		) (*domain.Available, bool, error) {
			available, ok := c.store.CheckDrift(ctx, current)
			return available, ok, nil
		})
	if !answered {
		return
	}
	if err != nil {
		slog.WarnContext(ctx, "arrow version check: record", "ns", arrow.Namespace, "err", err)
	}
	c.badge.Sync(ctx, arrow.Namespace)
}

func (c *versionCheck) CheckStale(
	ctx context.Context,
	arrow domain.Arrow,
	lastCheckedAt time.Time,
) {
	needs, err := c.store.NeedsVersionCheck(ctx, arrow.Namespace, lastCheckedAt)
	if err != nil || !needs {
		return
	}

	checkCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), versionCheckTimeout)
	go func() {
		defer cancel()
		c.check(checkCtx, arrow)
	}()
}

func (c *versionCheck) CheckVersionNow(
	ctx context.Context,
	ns domain.Namespace,
) {
	arrow, err := c.axArrow.Get(ctx, ns.String())
	if err != nil {
		return
	}

	checkCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), versionCheckTimeout)
	go func() {
		defer cancel()
		c.check(checkCtx, arrow)
	}()
}

func (c *versionCheck) CheckInstalledVersions(
	ctx context.Context,
) {
	views, err := c.store.List(ctx, nil)
	if err != nil {
		slog.WarnContext(ctx, "arrow version check: list installed rows", "err", err)
		return
	}
	for _, view := range views {
		c.checkInstalled(ctx, view.Versions)
	}
}

func (c *versionCheck) checkInstalled(
	ctx context.Context,
	versions []models.VersionView,
) {
	for _, version := range versions {
		c.checkVersion(ctx, version)
	}
}

func (c *versionCheck) checkVersion(
	ctx context.Context,
	version models.VersionView,
) {
	if ctx.Err() != nil || version.Metadata.InstalledAt.IsZero() {
		return
	}
	c.checkClaimed(ctx, version.Namespace)
}

func (c *versionCheck) checkClaimed(
	ctx context.Context,
	ns domain.Namespace,
) {
	needs, err := c.store.NeedsVersionCheck(ctx, ns, time.Time{})
	if err != nil || !needs {
		return
	}
	arrow, err := c.axArrow.Get(ctx, ns.String())
	if err != nil {
		return
	}
	checkCtx, cancel := context.WithTimeout(ctx, versionCheckTimeout)
	defer cancel()
	c.check(checkCtx, arrow)
}
