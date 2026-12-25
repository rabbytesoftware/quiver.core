package runtimeinternal

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/char2cs/asynx"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/stop"
	"github.com/rabbytesoftware/quiver.core/internal/core/tick"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/transcript"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type drain struct {
	axRuntime   asynx.Asynx[domainRuntime.ArrowRuntime]
	hooks       CatalogHooks
	ns          domain.Namespace
	executionID string
	method      string
	attacher    attacher
	release     func()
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
	defer d.hooks.portsMayChange(ctx, d.ns)
	d.execution(ctx, exec)
}

func (d *drain) events(
	ctx context.Context,
	exec wizardPkg.Execution,
) {
	d.report = drainReport{}
	for {
		evt, ok := d.next(ctx, exec)
		if !ok {
			return
		}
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
	d.noteWriters(ctx, evt.Writers())
	if d.report.superseded {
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
		d.report.superseded = closeSurface(ctx, d.hooks, d.axRuntime, d.ns, d.executionID)
		d.report.surfaceReleased = !d.report.superseded
	case wizardPkg.EventKindLeft, wizardPkg.EventKindEnded:
	}
}

func (d *drain) noteWriters(
	ctx context.Context,
	writers []domainRuntime.ProcessID,
) {
	if d.hooks.Printout == nil || len(writers) == 0 {
		return
	}
	d.hooks.Printout.NoteWriters(ctx, d.ns, d.method, d.executionID, writers)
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
		cmd.Output = d.lastLines(ctx, evt.Printed)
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
	printed wizardPkg.Passage,
) string {
	if d.hooks.Printout == nil {
		return ""
	}
	return d.hooks.Printout.LastLines(ctx, d.ns, d.method, d.executionID, transcript.Part{
		From: printed.From,
		To:   printed.To,
	})
}

func (d *drain) pid(
	ctx context.Context,
	evt wizardPkg.Event,
) {
	d.dropped(ctx, "pid", SendRetryingConflicts(ctx, d.axRuntime, runtimecmds.RecordPID{
		Namespace:   d.ns,
		ExecutionID: d.executionID,
		Process:     evt.Process,
	}))
}

func (d *drain) openedSurface(
	ctx context.Context,
	evt wizardPkg.Event,
) {
	if evt.Surface == nil {
		return
	}
	d.report.superseded = sendSurface(ctx, d.axRuntime, d.ns, d.executionID, *evt.Surface)
	d.report.surfaceReleased = false
	if d.report.superseded || evt.Surface.Ready || d.hooks.SurfaceReady == nil {
		return
	}
	probe := &surfaceProbe{
		axRuntime:   d.axRuntime,
		ns:          d.ns,
		executionID: d.executionID,
		surface:     *evt.Surface,
		isReady:     d.hooks.SurfaceReady,
		pause:       tick.Pause,
	}
	d.hooks.Drains.Go(ctx, probe.run)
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
	d.report.isRowGone = isRefusedByAGoneRow(ctx, d.axRuntime, d.ns, err)
	if d.report.isRowGone {
		slog.DebugContext(ctx, "runtime: event dropped, its row is gone", "ns", d.ns, "event", what)
		return
	}
	slog.ErrorContext(ctx, "runtime: recording an event failed", "ns", d.ns, "event", what, "err", err)
}

func (d *drain) finish(
	ctx context.Context,
	exec wizardPkg.Execution,
) {
	ctx = context.WithoutCancel(ctx)
	outcome := exec.Outcome()
	if d.report.goesOn || outcome == "" {
		slog.DebugContext(ctx, "runtime: the run goes on without Core", "ns", d.ns)
		return
	}
	d.release()
	if d.report.superseded {
		return
	}
	if outcome == domainRuntime.ExecutionOutcomeSuccess {
		d.stampCatalog(ctx)
		d.removePrintout(ctx)
	}
	left := exec.Left()
	isRecorded := d.end(ctx, outcome, left)
	if d.report.isRowGone {
		d.releaseSurface()
	}
	if !isRecorded {
		return
	}
	if left != nil {
		d.followLeft(ctx)
		return
	}
	d.releaseSurface()
	if d.method != domain.MethodUpdate {
		d.reconcileVersionBadge(ctx)
	}
}

func (d *drain) releaseSurface() {
	if d.hooks.CloseSurface == nil || d.report.surfaceReleased {
		return
	}
	d.hooks.CloseSurface(d.ns)
}

func (d *drain) end(
	ctx context.Context,
	outcome domainRuntime.ExecutionOutcome,
	left *domainRuntime.Process,
) bool {
	end := runtimecmds.EndExecution{Namespace: d.ns, ExecutionID: d.executionID, Outcome: outcome, Left: left}
	err := SendRetryingConflicts(ctx, d.axRuntime, end)
	isSuperseded := errors.Is(err, apperrors.ErrExecutionSuperseded)
	if isSuperseded && d.isLeftToTheStop(ctx) {
		return false
	}
	if isSuperseded {
		err = SendRetryingConflicts(ctx, d.axRuntime, end)
	}
	d.dropped(ctx, "end", err)
	return err == nil
}

func (d *drain) isLeftToTheStop(
	ctx context.Context,
) bool {
	err := SendRetryingConflicts(ctx, d.axRuntime, stop.EndRun{Namespace: d.ns, ExecutionID: d.executionID})
	if errors.Is(err, apperrors.ErrExecutionSuperseded) {
		return false
	}
	d.dropped(ctx, "end", err)
	return true
}

func (d *drain) followLeft(
	ctx context.Context,
) {
	rt, err := d.axRuntime.Get(ctx, d.ns.String())
	if err != nil || rt.State != domain.ArrowStateRunning || rt.Execution == nil || !rt.Execution.IsOver {
		return
	}
	follow(ctx, rt, *rt.Process, d.hooks, d.axRuntime, d.attacher)
}

func (d *drain) stampCatalog(
	ctx context.Context,
) {
	err := d.stamp(ctx, time.Now().UTC())
	if err == nil || isRefusedByAGoneRow(ctx, d.axRuntime, d.ns, err) {
		return
	}
	slog.ErrorContext(ctx, "runtime: stamping the catalog failed", "ns", d.ns, "method", d.method, "err", err)
}

func (d *drain) removePrintout(
	ctx context.Context,
) {
	if d.method != domain.MethodUninstall || d.hooks.Printout == nil {
		return
	}
	d.hooks.Printout.Remove(ctx, d.ns)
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
