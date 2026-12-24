package runtimeinternal

import (
	"context"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/placement"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func recordApp(
	ctx context.Context,
	exec wizardPkg.Execution,
	report drainReport,
	req wizardPkg.RunRequest,
	hooks CatalogHooks,
) {
	if hooks.Placement == nil || report.superseded {
		return
	}
	err := hooks.Placement.RunEnded(ctx, placement.Run{
		Namespace:  req.Namespace,
		Method:     req.Method,
		WorkDir:    req.WorkDir,
		Outcome:    exec.Outcome(),
		FoundNoApp: report.foundNoApp,
	})
	if err != nil {
		slog.WarnContext(ctx, "runtime: whether an app was placed isn't recorded", "ns", req.Namespace, "err", err)
	}
}

func recordInterruptedApp(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	apps placement.Placement,
) {
	if apps == nil || rt.Execution == nil || !changesWhatIsPlaced(rt.State) {
		return
	}
	err := apps.RunInterrupted(ctx, placement.Run{
		Namespace: rt.Ref,
		Method:    rt.Execution.Method,
		WorkDir:   rt.Execution.WorkDir,
	})
	if err != nil {
		slog.WarnContext(ctx, "crash recovery: whether an app was placed isn't recorded", "ns", rt.Ref, "err", err)
	}
}

func changesWhatIsPlaced(
	state domain.ArrowState,
) bool {
	return state == domain.ArrowStateInstalling ||
		state == domain.ArrowStateUpdating ||
		state == domain.ArrowStateUninstalling
}
