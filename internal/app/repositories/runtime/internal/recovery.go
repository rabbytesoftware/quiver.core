package runtimeinternal

import (
	"context"
	"log/slog"
	"slices"

	"github.com/char2cs/asynx"
	"golang.org/x/sync/errgroup"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

const recoveriesAtOnce = 8

type RecoveryOption func(
	r *recovery,
)

type recovery struct {
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime]
	processes processes
	attacher  attacher
	hooks     CatalogHooks
	recovered chan struct{}
	endedLate func(
		ctx context.Context,
	)
}

func WithHooks(
	hooks CatalogHooks,
) RecoveryOption {
	return func(
		r *recovery,
	) {
		r.hooks = hooks
	}
}

func WithLateEnds(
	endedLate func(
		ctx context.Context,
	),
) RecoveryOption {
	return func(
		r *recovery,
	) {
		r.endedLate = endedLate
	}
}

func RecoverTransients(
	ctx context.Context,
	listArrows func(ctx context.Context) ([]models.ArrowView, error),
	listRuntimeAggregates func(ctx context.Context) ([]domain.Namespace, error),
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w wizardPkg.Wizard,
	opts ...RecoveryOption,
) {
	r := &recovery{
		axRuntime: axRuntime,
		processes: w,
		attacher:  w,
		recovered: make(chan struct{}),
		endedLate: func(context.Context) {},
	}
	defer close(r.recovered)
	for _, opt := range opts {
		opt(r)
	}

	var rows errgroup.Group
	rows.SetLimit(recoveriesAtOnce)
	for _, ns := range collectRecoveryNamespaces(ctx, listArrows, listRuntimeAggregates) {
		rows.Go(r.recovering(ctx, ns))
	}
	_ = rows.Wait()
}

func (r *recovery) recovering(
	ctx context.Context,
	ns domain.Namespace,
) func() error {
	return func() error {
		r.row(ctx, ns)
		return nil
	}
}

func collectRecoveryNamespaces(
	ctx context.Context,
	listArrows func(ctx context.Context) ([]models.ArrowView, error),
	listRuntimeAggregates func(ctx context.Context) ([]domain.Namespace, error),
) []domain.Namespace {
	found := cataloguedNamespaces(ctx, listArrows)
	stored, err := listRuntimeAggregates(ctx)
	if err != nil {
		slog.WarnContext(ctx, "crash recovery: list runtime store", "err", err)
	}
	found = append(found, stored...)
	slices.Sort(found)
	return slices.Compact(found)
}

func cataloguedNamespaces(
	ctx context.Context,
	listArrows func(
		ctx context.Context,
	) ([]models.ArrowView, error),
) (found []domain.Namespace) {
	views, err := listArrows(ctx)
	if err != nil {
		slog.WarnContext(ctx, "crash recovery: list catalog", "err", err)
	}
	for _, view := range views {
		found = append(found, namespacesOf(view)...)
	}
	return found
}

func namespacesOf(
	view models.ArrowView,
) []domain.Namespace {
	found := make([]domain.Namespace, len(view.Versions))
	for i, version := range view.Versions {
		found[i] = version.Namespace
	}
	return found
}
