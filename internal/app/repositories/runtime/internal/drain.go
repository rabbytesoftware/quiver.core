package runtimeinternal

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type drain struct {
	axRuntime   asynx.Asynx[domainRuntime.ArrowRuntime]
	hooks       CatalogHooks
	ns          domain.Namespace
	executionID string
	method      string
	processes   ender
	report      drainReport
}

func (d *drain) execution(
	ctx context.Context,
	exec wizardPkg.Execution,
) {
	d.events(ctx, exec)
	d.finish(ctx, exec)
}

func (d *drain) adopted(
	ctx context.Context,
	exec wizardPkg.Execution,
) {
	d.execution(ctx, exec)
	if d.hooks.Printout != nil {
		d.hooks.Printout.Close(ctx, d.ns, d.method, d.executionID)
	}
}

func (d *drain) events(
	ctx context.Context,
	exec wizardPkg.Execution,
) {
	d.report = drainReport{}
	for evt, ok := d.next(ctx, exec); ok; evt, ok = d.next(ctx, exec) {
		d.apply(context.WithoutCancel(ctx), evt)
	}
}

func (d *drain) next(
	ctx context.Context,
	exec wizardPkg.Execution,
) (wizardPkg.Event, bool) {
	select {
	case evt, ok := <-exec.Events():
		return evt, ok
	case <-ctx.Done():
		return d.pending(exec)
	}
}

func (d *drain) pending(
	exec wizardPkg.Execution,
) (wizardPkg.Event, bool) {
	select {
	case evt, ok := <-exec.Events():
		return evt, ok
	default:
		d.report.goesOn = true
		return wizardPkg.Event{}, false
	}
}

func (d *drain) apply(
	ctx context.Context,
	evt wizardPkg.Event,
) {
	if d.report.superseded && evt.Kind != wizardPkg.EventKindPID {
		return
	}
	d.report.observe(evt)
	switch evt.Kind {
	case wizardPkg.EventKindStepStarted:
		d.step(ctx, evt, domainRuntime.StepStatusRunning)
	case wizardPkg.EventKindStepCompleted:
		d.step(ctx, evt, domainRuntime.StepStatusCompleted)
	case wizardPkg.EventKindStepFailed:
		d.step(ctx, evt, domainRuntime.StepStatusFailed)
	case wizardPkg.EventKindPID:
		d.pid(ctx, evt)
	case wizardPkg.EventKindSurface:
		d.openedSurface(ctx, evt)
	case wizardPkg.EventKindSurfaceClosed:
		d.report.superseded = closeSurface(ctx, d.hooks, d.axRuntime, d.ns.String(), d.executionID)
		d.report.surfaceReleased = !d.report.superseded
	case wizardPkg.EventKindEnded:
	}
}

func (d *drain) step(
	ctx context.Context,
	evt wizardPkg.Event,
	status domainRuntime.StepStatus,
) {
	cmd := runtimecmds.AdvanceStep{
		Namespace:   d.ns,
		ExecutionID: d.executionID,
		StepIndex:   evt.StepIndex,
		ToStatus:    status,
	}
	if status == domainRuntime.StepStatusFailed {
		cmd.Output = d.lastLines(ctx)
	}
	if evt.Err != nil {
		cmd.Error = new(evt.Err.Error())
	}
	if evt.Note != "" {
		cmd.Note = &evt.Note
	}
	d.dropped(ctx, "step", SendRetryingConflicts(ctx, d.axRuntime, cmd))
}

func (d *drain) lastLines(
	ctx context.Context,
) string {
	if d.hooks.Printout == nil {
		return ""
	}
	return d.hooks.Printout.LastLines(ctx, d.ns, d.method, d.executionID)
}

func (d *drain) pid(
	ctx context.Context,
	evt wizardPkg.Event,
) {
	err := SendRetryingConflicts(ctx, d.axRuntime, runtimecmds.RecordPID{
		Namespace:   d.ns,
		ExecutionID: d.executionID,
		PID:         evt.PID,
		StartedAt:   evt.StartedAt,
	})
	d.dropped(ctx, "pid", err)
	if errors.Is(err, asynxModels.ErrValidation) {
		d.endLate(ctx, evt.PID)
	}
}

func (d *drain) endLate(
	ctx context.Context,
	pid int,
) {
	slog.InfoContext(ctx, "runtime: ending a program that started after its run was over", "ns", d.ns, "pid", pid)
	if err := d.processes.EndProcess(ctx, pid); err != nil {
		slog.ErrorContext(ctx, "runtime: that program could not be ended", "ns", d.ns, "pid", pid, "err", err)
	}
}

func (d *drain) openedSurface(
	ctx context.Context,
	evt wizardPkg.Event,
) {
	if evt.Surface == nil {
		return
	}
	d.report.superseded = sendSurface(ctx, d.axRuntime, d.ns.String(), d.executionID, *evt.Surface)
	d.report.surfaceReleased = false
	if d.report.superseded {
		return
	}
	go probeSurface(ctx, d.hooks, d.axRuntime, d.ns.String(), d.executionID, *evt.Surface,
		surfaceProbeInterval, surfaceProbeMaxInterval)
}

func (d *drain) dropped(
	ctx context.Context,
	what string,
	err error,
) {
	if err == nil {
		return
	}
	d.report.superseded = errors.Is(err, apperrors.ErrExecutionSuperseded)
	if d.report.superseded {
		slog.DebugContext(ctx, "runtime: event dropped, execution superseded", "ns", d.ns, "event", what)
		return
	}
	slog.ErrorContext(ctx, "runtime: recording an event failed", "ns", d.ns, "event", what, "err", err)
}

func (d *drain) finish(
	ctx context.Context,
	exec wizardPkg.Execution,
) {
	if d.report.superseded {
		return
	}
	ctx = context.WithoutCancel(ctx)
	outcome := exec.Outcome()
	if d.report.goesOn || outcome == "" {
		slog.DebugContext(ctx, "runtime: the run goes on without Core", "ns", d.ns)
		return
	}
	if outcome == domainRuntime.ExecutionOutcomeSuccess {
		d.stampCatalog(ctx)
	}
	if !d.end(ctx, outcome) {
		return
	}
	if d.hooks.CloseSurface != nil && !d.report.surfaceReleased {
		d.hooks.CloseSurface(d.ns)
	}
	if d.method != domain.MethodUpdate {
		d.reconcileVersionBadge(ctx)
	}
}

func (d *drain) end(
	ctx context.Context,
	outcome domainRuntime.ExecutionOutcome,
) bool {
	err := SendRetryingConflicts(ctx, d.axRuntime, runtimecmds.EndExecution{
		Namespace:   d.ns,
		ExecutionID: d.executionID,
		Outcome:     outcome,
	})
	d.dropped(ctx, "end", err)
	return err == nil
}

func (d *drain) stampCatalog(
	ctx context.Context,
) {
	if err := d.stamp(ctx, time.Now().UTC()); err != nil {
		slog.ErrorContext(ctx, "runtime: stamping the catalog failed", "ns", d.ns, "method", d.method, "err", err)
	}
}

func (d *drain) stamp(
	ctx context.Context,
	at time.Time,
) error {
	switch d.method {
	case domain.MethodInstall:
		return d.hooks.MarkInstalled(ctx, d.ns, at)
	case domain.MethodUninstall:
		return d.hooks.MarkUninstalled(ctx, d.ns)
	case domain.MethodExecute:
		return d.hooks.MarkLastUsed(ctx, d.ns, at)
	default:
		return nil
	}
}

func (d *drain) reconcileVersionBadge(
	ctx context.Context,
) {
	if d.hooks.ReconcileVersionBadge == nil {
		return
	}
	if err := d.hooks.ReconcileVersionBadge(ctx, d.ns); err != nil {
		slog.WarnContext(ctx, "runtime: reconcile version badge after execution", "ns", d.ns, "err", err)
	}
}
