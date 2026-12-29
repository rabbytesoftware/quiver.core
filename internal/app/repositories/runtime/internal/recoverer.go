package runtimeinternal

import (
	"context"
	"log/slog"

	"github.com/char2cs/asynx"
	"golang.org/x/sync/errgroup"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/later"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

const recoveriesAtOnce = 8

type recoverer struct {
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime]
	processes processes
	attacher  attacher
	hooks     CatalogHooks
	recovered chan struct{}
	finished  later.List[domainRuntime.ArrowRuntime]
}

func NewRecovery(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w wizardPkg.Wizard,
	hooks CatalogHooks,
) Recovery {
	return &recoverer{
		axRuntime: axRuntime,
		processes: w,
		attacher:  w,
		hooks:     hooks,
		recovered: make(chan struct{}),
	}
}

func (r *recoverer) RecoverTransients(
	ctx context.Context,
	listArrows func(
		ctx context.Context,
	) ([]models.ArrowView, error),
	listRuntimeAggregates func(
		ctx context.Context,
	) ([]domain.Namespace, error),
) {
	var rows errgroup.Group
	rows.SetLimit(recoveriesAtOnce)
	for _, ns := range collectRecoveryNamespaces(ctx, listArrows, listRuntimeAggregates) {
		rows.Go(r.recovering(ctx, ns))
	}
	_ = rows.Wait()
	close(r.recovered)
	r.concludeFinished(ctx)
}

func (r *recoverer) concludeFinished(
	ctx context.Context,
) {
	for _, rt := range r.finished.Take() {
		r.concludeRun(ctx, rt)
	}
}

func (r *recoverer) concludeRun(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	slog.InfoContext(ctx, "crash recovery: every step of a run had ended", "ns", rt.Ref, "method", rt.Execution.Method)
	r.logFailure(ctx, rt.Ref, r.drainOf(rt).concludeCutOff(ctx))
}

func (r *recoverer) drainOf(
	rt domainRuntime.ArrowRuntime,
) *drain {
	return &drain{
		axRuntime:   r.axRuntime,
		hooks:       r.hooks,
		ns:          rt.Ref,
		executionID: rt.Execution.ID,
		method:      rt.Execution.Method,
	}
}

func (r *recoverer) logFailure(
	ctx context.Context,
	ns domain.Namespace,
	err error,
) {
	if err != nil {
		slog.ErrorContext(ctx, "crash recovery: a write failed, the next start does it again", "ns", ns, "err", err)
	}
}

func (r *recoverer) recovering(
	ctx context.Context,
	ns domain.Namespace,
) func() error {
	return func() error {
		r.row(ctx, ns)
		return nil
	}
}

// collectRecoveryNamespaces merges catalog namespaces with runtime-store aggregate
// namespaces, deduplicated. Either source failing is logged and skipped, never fatal.
func collectRecoveryNamespaces(
	ctx context.Context,
	listArrows func(ctx context.Context) ([]models.ArrowView, error),
	listRuntimeAggregates func(ctx context.Context) ([]domain.Namespace, error),
) []domain.Namespace {
	seen := make(map[string]struct{})
	var out []domain.Namespace

	add := func(ns domain.Namespace) {
		key := ns.String()
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, ns)
	}

	if items, err := listArrows(ctx); err != nil {
		slog.WarnContext(ctx, "crash recovery: list catalog", "err", err)
	} else {
		for _, vm := range items {
			for _, ver := range vm.Versions {
				add(ver.Namespace)
			}
		}
	}

	if aggs, err := listRuntimeAggregates(ctx); err != nil {
		slog.WarnContext(ctx, "crash recovery: list runtime store", "err", err)
	} else {
		for _, ns := range aggs {
			add(ns)
		}
	}

	return out
}
