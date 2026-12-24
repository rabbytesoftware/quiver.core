package runtimeinternal

import (
	"context"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/placement"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (d *drain) recordApp(
	ctx context.Context,
	outcome domainRuntime.ExecutionOutcome,
) {
	if d.hooks.Placement == nil {
		return
	}
	err := d.hooks.Placement.RunEnded(ctx, placement.Run{
		Namespace:  d.ns,
		Method:     d.method,
		WorkDir:    d.workDir,
		Outcome:    outcome,
		FoundNoApp: d.report.foundNoApp,
	})
	if err != nil {
		slog.WarnContext(ctx, "runtime: whether an app was placed isn't recorded", "ns", d.ns, "err", err)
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
