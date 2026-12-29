package versioncheck

import (
	"context"
	"log/slog"
	"sync/atomic"

	"github.com/char2cs/asynx"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Badge interface {
	HoldBadgeWhile(
		settling func(ns domain.Namespace) bool,
	)
	Sync(
		ctx context.Context,
		ns domain.Namespace,
	)
}

type badge struct {
	axArrow     asynx.Asynx[domain.Arrow]
	setOutdated func(ctx context.Context, ns domain.Namespace, outdated bool) error
	held        atomic.Pointer[func(ns domain.Namespace) bool]
}

func NewBadge(
	axArrow asynx.Asynx[domain.Arrow],
	setOutdated func(ctx context.Context, ns domain.Namespace, outdated bool) error,
) Badge {
	return &badge{axArrow: axArrow, setOutdated: setOutdated}
}

func (b *badge) HoldBadgeWhile(
	settling func(ns domain.Namespace) bool,
) {
	b.held.Store(&settling)
}

func (b *badge) Sync(
	ctx context.Context,
	ns domain.Namespace,
) {
	if held := b.held.Load(); held != nil && (*held)(ns) {
		return
	}
	row, err := b.axArrow.Get(ctx, ns.String())
	if err != nil {
		slog.WarnContext(ctx, "arrow version check: re-read row", "ns", ns, "err", err)
		return
	}
	b.set(ctx, ns, row.Available != nil)
}

func (b *badge) set(
	ctx context.Context,
	ns domain.Namespace,
	outdated bool,
) {
	if b.setOutdated == nil {
		return
	}

	if err := b.setOutdated(ctx, ns, outdated); err != nil {
		slog.WarnContext(ctx, "arrow version check: sync runtime state",
			"ns", ns, "outdated", outdated, "err", err)
	}
}
