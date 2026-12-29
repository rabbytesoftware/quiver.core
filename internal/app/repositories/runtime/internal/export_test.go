package runtimeinternal

import (
	"context"
	"time"

	"github.com/char2cs/asynx"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func DrainExecution(
	ctx context.Context,
	exec wizardPkg.Execution,
	ns string,
	executionID string,
	method string,
	markInstalled func(ctx context.Context, ns domain.Namespace, at time.Time) error,
	markUninstalled func(ctx context.Context, ns domain.Namespace) error,
	markLastUsed func(ctx context.Context, ns domain.Namespace, at time.Time) error,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	reconcileVersionBadge ...func(ctx context.Context, ns domain.Namespace) error,
) {
	hooks := CatalogHooks{
		MarkInstalled:   markInstalled,
		MarkUninstalled: markUninstalled,
		MarkLastUsed:    markLastUsed,
	}
	if len(reconcileVersionBadge) > 0 {
		hooks.ReconcileVersionBadge = reconcileVersionBadge[0]
	}

	d := drain{axRuntime: axRuntime, hooks: hooks, ns: domain.Namespace(ns), executionID: executionID, method: method}
	d.execution(ctx, exec)
}

// SuperviseExecution exposes superviseExecution for tests.
func SuperviseExecution(
	ctx context.Context,
	exec wizardPkg.Execution,
	req wizardPkg.RunRequest,
	executionID string,
	hooks CatalogHooks,
	w wizardPkg.Wizard,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) {
	superviseExecution(ctx, exec, req, executionID, hooks, w, axRuntime)
}

func DrainExecutionWithHooks(
	ctx context.Context,
	exec wizardPkg.Execution,
	ns string,
	executionID string,
	method string,
	hooks CatalogHooks,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) {
	d := drain{axRuntime: axRuntime, hooks: hooks, ns: domain.Namespace(ns), executionID: executionID, method: method}
	d.execution(ctx, exec)
}

func DrainEvents(
	ctx context.Context,
	exec wizardPkg.Execution,
	ns string,
	executionID string,
	hooks CatalogHooks,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) bool {
	d := drain{axRuntime: axRuntime, hooks: hooks, ns: domain.Namespace(ns), executionID: executionID}
	d.events(ctx, exec)
	return d.report.superseded
}

func ProbeSurface(
	ctx context.Context,
	hooks CatalogHooks,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
	executionID string,
	surface domainRuntime.Surface,
	pause func(
		ctx context.Context,
		length time.Duration,
	) bool,
) {
	probe := &surfaceProbe{
		axRuntime:   axRuntime,
		ns:          ns,
		executionID: executionID,
		surface:     surface,
		isReady:     hooks.SurfaceReady,
		pause:       pause,
	}
	probe.run(ctx)
}

// ConflictRetryAttempts exposes conflictRetryAttempts for tests.
const ConflictRetryAttempts = conflictRetryAttempts

// SendRecoverInterrupted exposes sendRecoverInterrupted for tests.
func SendRecoverInterrupted(
	ctx context.Context,
	ns domain.Namespace,
	from domain.ArrowState,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) {
	sendRecoverInterrupted(ctx, ns, domainRuntime.ArrowRuntime{State: from}, axRuntime)
}

// RecoverRunning exposes recoverRunning for tests.
func RecoverRunning(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w wizardPkg.Wizard,
) {
	recoverRunning(ctx, ns, rt, axRuntime, w, nil)
}
