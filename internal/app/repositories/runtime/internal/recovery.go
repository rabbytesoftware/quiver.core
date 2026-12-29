package runtimeinternal

import (
	"context"
	"log/slog"

	"github.com/char2cs/asynx"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func RecoverTransients(
	ctx context.Context,
	listArrows func(ctx context.Context) ([]models.ArrowView, error),
	listRuntimeAggregates func(ctx context.Context) ([]domain.Namespace, error),
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w wizardPkg.Wizard,
	hooks CatalogHooks,
	tryAddDrain func(endsWithCore bool) (func(), bool),
) {
	for _, ns := range collectRecoveryNamespaces(ctx, listArrows, listRuntimeAggregates) {
		if preloadErr := axRuntime.Preload(ctx, ns.String()); preloadErr != nil {
			continue
		}
		rt, getErr := axRuntime.Get(ctx, ns.String())
		if getErr != nil || rt.Ref == "" {
			continue
		}
		switch rt.State {
		case domain.ArrowStateRunning:
			recoverRunning(ctx, rt, hooks, w, axRuntime, tryAddDrain)
		case domain.ArrowStateStopping:
			sendRecoverInterrupted(ctx, ns, rt.State, axRuntime)
			recoverUnstopped(ctx, ns, hooks, w, axRuntime, tryAddDrain)
		case domain.ArrowStateInstalling,
			domain.ArrowStateUninstalling,
			domain.ArrowStateUpdating:
			endLeftOver(ctx, w, rt)
			sendRecoverInterrupted(ctx, ns, rt.State, axRuntime)
		case domain.ArrowStateDraining:
			sendRecoverInterrupted(ctx, ns, rt.State, axRuntime)
		case domain.ArrowStateAbsent,
			domain.ArrowStateReady,
			domain.ArrowStateDetached,
			domain.ArrowStateRemoved,
			domain.ArrowStateOutdated:
		}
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

func EndProgram(
	ctx context.Context,
	w wizardPkg.Wizard,
	rt domainRuntime.ArrowRuntime,
) error {
	run := rt.Execution
	if run != nil && run.Stopping != nil {
		run = run.Stopping
	}
	if run == nil {
		return nil
	}
	return w.EndProgram(ctx, rt.Ref, run.ID, run.PID, run.StartedAt)
}

func endLeftOver(
	ctx context.Context,
	w wizardPkg.Wizard,
	rt domainRuntime.ArrowRuntime,
) {
	if err := EndProgram(ctx, w, rt); err != nil {
		slog.WarnContext(ctx, "crash recovery: a program was left running", "ns", rt.Ref, "from", rt.State, "err", err)
	}
}

func endLeftBeside(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	w wizardPkg.Wizard,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) {
	beside := rt.Execution.Beside
	if beside == nil {
		return
	}
	rt.Execution = beside
	endLeftOver(ctx, w, rt)
	sendEndExecution(ctx, axRuntime, rt.Ref.String(), beside.ID, domainRuntime.ExecutionOutcomeCancelled)
}

func recoverRunning(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	hooks CatalogHooks,
	w wizardPkg.Wizard,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	tryAddDrain func(endsWithCore bool) (func(), bool),
) {
	if rt.Execution == nil {
		sendRecoverInterrupted(ctx, rt.Ref, rt.State, axRuntime)
		return
	}
	endLeftBeside(ctx, rt, w, axRuntime)
	outlasting := context.WithoutCancel(ctx)
	request := requestOf(rt)
	exec := w.Resume(outlasting, request)
	superviseInBackground(outlasting, exec, request, rt.Execution.ID, hooks, w, axRuntime, tryAddDrain)
}

func recoverUnstopped(
	ctx context.Context,
	ns domain.Namespace,
	hooks CatalogHooks,
	w wizardPkg.Wizard,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	tryAddDrain func(endsWithCore bool) (func(), bool),
) {
	rt, err := axRuntime.Get(ctx, ns.String())
	if err != nil {
		slog.WarnContext(ctx, "crash recovery: read an arrow whose stop was cut off", "ns", ns, "err", err)
		return
	}
	if rt.State == domain.ArrowStateRunning {
		recoverRunning(ctx, rt, hooks, w, axRuntime, tryAddDrain)
	}
}

func sendDetached(
	ctx context.Context,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns string,
) {
	if err := sendRetryingConflicts(ctx, axRuntime, runtimecmds.RecordDetached{Namespace: domain.Namespace(ns)}); err != nil {
		slog.WarnContext(ctx, "runtime: living program not recorded as detached", "ns", ns, "err", err)
	}
}

func sendRecoverInterrupted(
	ctx context.Context,
	ns domain.Namespace,
	from domain.ArrowState,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
) {
	if _, err := axRuntime.SendWait(
		ctx,
		runtimecmds.RecoverInterrupted{Namespace: ns},
	); err != nil {
		slog.WarnContext(
			ctx,
			"crash recovery: failed to recover",
			"ns", ns,
			"from", from,
			"err", err,
		)

		return
	}
	slog.InfoContext(
		ctx,
		"crash recovery: recovered",
		"ns", ns,
		"from", from,
	)
}
