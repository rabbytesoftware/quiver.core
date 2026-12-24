package runtimeinternal

import (
	"context"
	"log/slog"
	"slices"

	"github.com/char2cs/asynx"
	"golang.org/x/sync/errgroup"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/later"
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
	takenAway func(
		ctx context.Context,
		ns domain.Namespace,
	)
	goodbyes     later.List[domain.Namespace]
	finished     later.List[domainRuntime.ArrowRuntime]
	dependencies map[domain.Namespace]bool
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

func WithTakenAway(
	takenAway func(
		ctx context.Context,
		ns domain.Namespace,
	),
) RecoveryOption {
	return func(
		r *recovery,
	) {
		r.takenAway = takenAway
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
	catalogued := cataloguedVersions(ctx, listArrows)
	r := &recovery{
		axRuntime: axRuntime,
		processes: w,
		attacher:  w,
		recovered: make(chan struct{}),
		endedLate: func(context.Context) {},
		takenAway: func(context.Context, domain.Namespace) {},

		dependencies: dependenciesIn(catalogued),
	}
	for _, opt := range opts {
		opt(r)
	}

	var rows errgroup.Group
	rows.SetLimit(recoveriesAtOnce)
	for _, ns := range collectRecoveryNamespaces(ctx, catalogued, listRuntimeAggregates) {
		rows.Go(r.recovering(ctx, ns))
	}
	_ = rows.Wait()
	close(r.recovered)
	r.concludeFinished(ctx)
	r.tellTakenAway(ctx)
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
	catalogued []models.VersionView,
	listRuntimeAggregates func(ctx context.Context) ([]domain.Namespace, error),
) []domain.Namespace {
	found := namespacesOf(catalogued)
	stored, err := listRuntimeAggregates(ctx)
	if err != nil {
		slog.WarnContext(ctx, "crash recovery: list runtime store", "err", err)
	}
	found = append(found, stored...)
	slices.Sort(found)
	return slices.Compact(found)
}

func cataloguedVersions(
	ctx context.Context,
	listArrows func(
		ctx context.Context,
	) ([]models.ArrowView, error),
) (found []models.VersionView) {
	views, err := listArrows(ctx)
	if err != nil {
		slog.WarnContext(ctx, "crash recovery: list catalog", "err", err)
	}
	for _, view := range views {
		found = append(found, view.Versions...)
	}
	return found
}

func dependenciesIn(
	catalogued []models.VersionView,
) map[domain.Namespace]bool {
	dependencies := make(map[domain.Namespace]bool, len(catalogued))
	for _, version := range catalogued {
		dependencies[version.Namespace] = !version.Metadata.UserInstalled
	}
	return dependencies
}

func namespacesOf(
	catalogued []models.VersionView,
) []domain.Namespace {
	found := make([]domain.Namespace, len(catalogued))
	for i, version := range catalogued {
		found[i] = version.Namespace
	}
	return found
}
