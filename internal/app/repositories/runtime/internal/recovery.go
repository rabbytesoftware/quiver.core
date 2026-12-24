package runtimeinternal

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"golang.org/x/sync/errgroup"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/later"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

const recoveriesAtOnce = 8

type RecoveryOption func(
	r *recovery,
)

type Recovery interface {
	RecoverTransients(
		ctx context.Context,
		listArrows func(
			ctx context.Context,
		) ([]models.ArrowView, error),
		listRuntimeAggregates func(
			ctx context.Context,
		) ([]domain.Namespace, error),
		opts ...RecoveryOption,
	)
	PutOff(
		ctx context.Context,
		ns domain.Namespace,
		err error,
		again func(
			ctx context.Context,
		),
	)
	Resume(
		ctx context.Context,
	) error
	Settle(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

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
	) error
	unsettled    later.Unsettled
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
	) error,
) RecoveryOption {
	return func(
		r *recovery,
	) {
		r.takenAway = takenAway
	}
}

func NewRecovery(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w wizardPkg.Wizard,
) Recovery {
	return &recovery{
		axRuntime: axRuntime,
		processes: w,
		attacher:  w,
		recovered: make(chan struct{}),
		endedLate: func(context.Context) {},
		takenAway: func(context.Context, domain.Namespace) error { return nil },
	}
}

func (r *recovery) RecoverTransients(
	ctx context.Context,
	listArrows func(
		ctx context.Context,
	) ([]models.ArrowView, error),
	listRuntimeAggregates func(
		ctx context.Context,
	) ([]domain.Namespace, error),
	opts ...RecoveryOption,
) {
	for _, opt := range opts {
		opt(r)
	}
	catalogued := cataloguedVersions(ctx, listArrows)
	r.dependencies = dependenciesIn(catalogued)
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

func (r *recovery) concludeLater(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	if r.isEveryRowLookedAt() {
		r.concludeRun(ctx, rt)
		return
	}
	r.finished.Add(rt)
}

func (r *recovery) concludeFinished(
	ctx context.Context,
) {
	for _, rt := range r.finished.Take() {
		r.concludeRun(ctx, rt)
	}
}

func (r *recovery) concludeRun(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	slog.InfoContext(ctx, "crash recovery: every step of a run had ended", "ns", rt.Ref, "method", rt.Execution.Method)
	ended := &drain{
		axRuntime: r.axRuntime, hooks: r.hooks, ns: rt.Ref, executionID: rt.Execution.ID, method: rt.Execution.Method,
	}
	again := func(ctx context.Context) { r.concludeRun(ctx, rt) }
	r.putOffUnlessRefused(ctx, rt.Ref, ended.concludeAgain(ctx), again)
}

func (r *recovery) tellTakenAway(
	ctx context.Context,
) {
	for _, ns := range r.goodbyes.Take() {
		r.takeNeeds(ctx, ns)
	}
}

func (r *recovery) takeNeeds(
	ctx context.Context,
	ns domain.Namespace,
) {
	if err := r.takenAway(ctx, ns); err != nil {
		slog.WarnContext(ctx, "crash recovery: what an arrow needed is taken away at the next start", "ns", ns, "err", err)
		return
	}
	r.forgetNeeds(ctx, ns)
}

func (r *recovery) forgetNeeds(
	ctx context.Context,
	ns domain.Namespace,
) {
	again := func(ctx context.Context) { r.forgetNeeds(ctx, ns) }
	err := SendRetryingConflicts(ctx, r.axRuntime, runtimecmds.TakeNeeds{Namespace: ns})
	r.putOffUnlessRefused(ctx, ns, err, again)
}

func (r *recovery) PutOff(
	ctx context.Context,
	ns domain.Namespace,
	err error,
	again func(
		ctx context.Context,
	),
) {
	isPutOff := r.putOffUnlessRefused(ctx, ns, err, again)
	if isPutOff && !later.HoldsTurn(ctx) {
		r.endedLate(ctx)
	}
}

func (r *recovery) putOffUnlessRefused(
	ctx context.Context,
	ns domain.Namespace,
	err error,
	again func(
		ctx context.Context,
	),
) (isPutOff bool) {
	if err == nil {
		return false
	}
	if errors.Is(err, asynxModels.ErrValidation) {
		slog.WarnContext(ctx, "crash recovery: a write was refused", "ns", ns, "err", err)
		return false
	}
	slog.WarnContext(ctx, "crash recovery: it is written again later", "ns", ns, "err", err)
	r.unsettled.Add(ns, err, again)
	return true
}

func (r *recovery) Resume(
	ctx context.Context,
) error {
	failures := []error{}
	for _, ns := range r.unsettled.All() {
		failures = append(failures, r.Settle(ctx, ns))
	}
	return errors.Join(failures...)
}

func (r *recovery) Settle(
	ctx context.Context,
	ns domain.Namespace,
) error {
	defer r.tellTakenAway(context.WithoutCancel(ctx))
	return r.unsettled.Settle(ctx, ns)
}

func (r *recovery) isEveryRowLookedAt() bool {
	select {
	case <-r.recovered:
		return true
	default:
		return false
	}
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
