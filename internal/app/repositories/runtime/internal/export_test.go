package runtimeinternal

import (
	"context"
	"time"

	"github.com/char2cs/asynx"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type noProcesses struct{}

func (noProcesses) EndProcess(
	context.Context,
	int,
) error {
	return nil
}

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

	d := drain{axRuntime: axRuntime, hooks: hooks, ns: domain.Namespace(ns), executionID: executionID, method: method, processes: noProcesses{}}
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
	d := drain{axRuntime: axRuntime, hooks: hooks, ns: domain.Namespace(ns), executionID: executionID, method: method, processes: noProcesses{}}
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
	d := drain{axRuntime: axRuntime, hooks: hooks, ns: domain.Namespace(ns), executionID: executionID, processes: noProcesses{}}
	d.events(ctx, exec)
	return d.report.superseded
}

// ProbeSurface exposes probeSurface for tests.
func ProbeSurface(
	ctx context.Context,
	hooks CatalogHooks,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns string,
	executionID string,
	s domainRuntime.Surface,
	interval time.Duration,
	maxInterval time.Duration,
) {
	probeSurface(ctx, hooks, axRuntime, ns, executionID, s, interval, maxInterval)
}

// NextProbeInterval exposes nextProbeInterval for tests.
func NextProbeInterval(
	current time.Duration,
	ceiling time.Duration,
) time.Duration {
	return nextProbeInterval(current, ceiling)
}

// ConflictRetryAttempts exposes conflictRetryAttempts for tests.
const ConflictRetryAttempts = conflictRetryAttempts
