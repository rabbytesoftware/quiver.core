package runtimeinternal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/side"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/stop"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/readfault"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (r *recovery) row(
	ctx context.Context,
	ns domain.Namespace,
) {
	rt, isRead := r.read(ctx, ns)
	if !isRead {
		return
	}

	r.endBeside(ctx, ns, rt)
	switch rt.State {
	case domain.ArrowStateRunning:
		r.running(ctx, ns, rt)
	case domain.ArrowStateStopping:
		r.stopping(ctx, ns, rt)
	case domain.ArrowStateInstalling,
		domain.ArrowStateUninstalling,
		domain.ArrowStateUpdating,
		domain.ArrowStateDraining:
		r.lifecycle(ctx, ns, rt)
	case domain.ArrowStateAbsent:
		r.takeUp(rt)
	case domain.ArrowStateReady,
		domain.ArrowStateDetached,
		domain.ArrowStateRemoved,
		domain.ArrowStateOutdated:
	}
}

func (r *recovery) read(
	ctx context.Context,
	ns domain.Namespace,
) (rt domainRuntime.ArrowRuntime, isRead bool) {
	err := r.axRuntime.Preload(ctx, ns.String())
	if err == nil {
		rt, err = r.axRuntime.Get(ctx, ns.String())
	}
	if errors.Is(err, asynxModels.ErrNotFound) {
		return rt, false
	}
	if err != nil {
		r.putOff(ctx, ns, readfault.Of(ns, err))
		return rt, false
	}
	return rt, rt.Ref != ""
}

func (r *recovery) putOff(
	ctx context.Context,
	ns domain.Namespace,
	err error,
) {
	if errors.Is(err, apperrors.ErrStateUnreadable) {
		slog.ErrorContext(ctx, "crash recovery: a row can't be read and stays as it is", "ns", ns, "err", err)
		return
	}
	slog.WarnContext(ctx, "crash recovery: a row is looked at again later", "ns", ns, "err", err)
	r.unsettled.Add(ns, err)
}

func (r *recovery) takeUp(
	rt domainRuntime.ArrowRuntime,
) {
	if rt.NeedsLeft {
		r.goodbyes.Add(rt.Ref)
	}
}

func (r *recovery) endBeside(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	if rt.SideRun == nil {
		return
	}
	r.end(ctx, ns, processOf(rt.SideRun), func(
		ctx context.Context,
	) {
		r.record(ctx, rt, side.End{
			Namespace:   ns,
			ExecutionID: rt.SideRun.ID,
			Outcome:     domainRuntime.ExecutionOutcomeCancelled,
		})
	}, func(
		ctx context.Context,
		reason error,
	) {
		r.failBeside(ctx, ns, rt, reason)
	})
}

func (r *recovery) failBeside(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
	reason error,
) {
	message := reason.Error()
	r.record(ctx, rt, side.Advance{
		Namespace:   ns,
		ExecutionID: rt.SideRun.ID,
		StepIndex:   rt.SideRun.StepAtWork(),
		ToStatus:    domainRuntime.StepStatusFailed,
		Error:       &message,
	})
	r.record(ctx, rt, side.End{
		Namespace:   ns,
		ExecutionID: rt.SideRun.ID,
		Outcome:     domainRuntime.ExecutionOutcomeFailed,
		Unended:     processOf(rt.SideRun),
	})
}

func (r *recovery) running(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	process := rt.Process
	if process == nil {
		process = processOf(rt.Execution)
	}
	if r.isUnidentified(process) {
		r.recognise(ctx, ns, rt, process.PID)
		return
	}
	if rt.Execution == nil || r.processes.Living(*process) == nil {
		r.interrupt(ctx, ns, rt)
		return
	}
	if !process.HasInterface {
		r.follow(ctx, rt, *process)
		return
	}
	r.end(ctx, ns, process, r.interruption(ns, rt), func(
		ctx context.Context,
		_ error,
	) {
		r.follow(ctx, rt, *process)
	})
}

func (r *recovery) stopping(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	process := rt.Process
	if process != nil && r.isUnidentified(process) {
		r.record(ctx, rt, runtimecmds.RecordDetached{Namespace: ns})
		return
	}
	if process == nil && r.isUnidentified(processOf(rt.Execution)) {
		r.recognise(ctx, ns, rt, rt.Execution.PID)
		return
	}
	if process == nil || r.processes.Living(*process) == nil {
		r.interrupt(ctx, ns, rt)
		return
	}
	if !process.HasInterface {
		r.takeBack(ctx, ns, rt)
		return
	}
	r.end(ctx, ns, process, r.interruption(ns, rt), func(
		ctx context.Context,
		_ error,
	) {
		r.takeBack(ctx, ns, rt)
	})
}

func (r *recovery) takeBack(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	r.record(ctx, rt, stop.TakeBack{Namespace: ns})
	taken, err := r.axRuntime.Get(ctx, ns.String())
	if err != nil || taken.State != domain.ArrowStateRunning {
		return
	}
	r.follow(ctx, taken, *taken.Process)
}

func (r *recovery) follow(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	process domainRuntime.Process,
) {
	follow(context.WithoutCancel(ctx), rt, process, r.hooks, r.axRuntime, r.attacher)
	slog.InfoContext(ctx, "crash recovery: following the process again", "ns", rt.Ref, "pid", process.PID)
}

func (r *recovery) lifecycle(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	if changesFiles(rt.State) && rt.Execution != nil && rt.Execution.RanThrough() {
		r.finished.Add(rt)
		return
	}
	process := processOf(rt.Execution)
	if !process.HasInterface && !changesFiles(rt.State) {
		r.interrupt(ctx, ns, rt)
		return
	}
	r.end(ctx, ns, process, r.interruption(ns, rt), func(
		ctx context.Context,
		reason error,
	) {
		r.fail(ctx, ns, rt, reason)
	})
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
	if err := ended.concludeAgain(ctx); err != nil {
		r.putOffUnlessRefused(ctx, rt.Ref, err)
	}
}

func changesFiles(
	state domain.ArrowState,
) bool {
	return state == domain.ArrowStateInstalling ||
		state == domain.ArrowStateUpdating ||
		state == domain.ArrowStateUninstalling
}

func (r *recovery) fail(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
	reason error,
) {
	<-r.recovered
	message := reason.Error()
	r.record(ctx, rt, runtimecmds.AdvanceStep{
		Namespace:   ns,
		ExecutionID: rt.Execution.ID,
		StepIndex:   rt.Execution.StepAtWork(),
		ToStatus:    domainRuntime.StepStatusFailed,
		Error:       &message,
	})
	isRecorded := r.record(ctx, rt, runtimecmds.EndExecution{
		Namespace:   ns,
		ExecutionID: rt.Execution.ID,
		Outcome:     domainRuntime.ExecutionOutcomeFailed,
		Unended:     processOf(rt.Execution),
	})
	if isRecorded {
		r.closeSurface(ns, rt)
	}
}

func (r *recovery) interruption(
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) func(ctx context.Context) {
	return func(
		ctx context.Context,
	) {
		r.interrupt(ctx, ns, rt)
	}
}

func (r *recovery) interrupt(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	interrupted := runtimecmds.RecoverInterrupted{
		Namespace:    ns,
		ExecutionID:  idOf(rt.Execution),
		IsDependency: r.dependencies[ns],
	}
	if !r.record(ctx, rt, interrupted) {
		return
	}
	r.closeSurface(ns, rt)
	if r.dependencies[ns] && rt.State == domain.ArrowStateUninstalling {
		r.markUninstalled(ctx, ns)
		r.goodbyes.Add(ns)
	}
}

func (r *recovery) closeSurface(
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	if !hadInterface(rt) || r.hooks.CloseSurface == nil {
		return
	}
	r.hooks.CloseSurface(ns)
}

func (r *recovery) markUninstalled(
	ctx context.Context,
	ns domain.Namespace,
) {
	if r.hooks.MarkUninstalled == nil {
		return
	}
	if err := r.hooks.MarkUninstalled(ctx, ns); err != nil {
		slog.WarnContext(ctx, "crash recovery: stamping the catalog failed", "ns", ns, "err", err)
	}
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
	err := SendRetryingConflicts(ctx, r.axRuntime, runtimecmds.TakeNeeds{Namespace: ns})
	if err != nil {
		r.putOffUnlessRefused(ctx, ns, err)
	}
}

func (r *recovery) end(
	ctx context.Context,
	ns domain.Namespace,
	process *domainRuntime.Process,
	gone func(
		ctx context.Context,
	),
	goesOn func(
		ctx context.Context,
		reason error,
	),
) {
	if r.processes.Living(*process) == nil {
		gone(ctx)
		return
	}
	r.hooks.Drains.Linger(context.WithoutCancel(ctx), func(
		ctx context.Context,
	) {
		err := r.endLeft(ctx, ns, *process)
		conclude(context.WithoutCancel(ctx), err, gone, goesOn)
		r.tellEnded(ctx)
	})
}

func conclude(
	ctx context.Context,
	reason error,
	gone func(
		ctx context.Context,
	),
	goesOn func(
		ctx context.Context,
		reason error,
	),
) {
	if reason != nil {
		goesOn(ctx, reason)
		return
	}
	gone(ctx)
}

func (r *recovery) tellEnded(
	ctx context.Context,
) {
	<-r.recovered
	if ctx.Err() != nil {
		return
	}
	r.tellTakenAway(context.WithoutCancel(ctx))
	r.endedLate(context.WithoutCancel(ctx))
}

func (r *recovery) endLeft(
	ctx context.Context,
	ns domain.Namespace,
	process domainRuntime.Process,
) error {
	if err := r.processes.EndProcess(ctx, process); err != nil {
		slog.WarnContext(ctx, "crash recovery: a process that was left behind can't be ended",
			"ns", ns, "pid", process.PID, "err", err)
		return fmt.Errorf("process %d was left behind when Core ended and can't be ended: %w", process.PID, err)
	}
	slog.InfoContext(ctx, "crash recovery: ended a process that was left behind", "ns", ns, "pid", process.PID)
	return nil
}

func (r *recovery) record(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
) bool {
	if _, err := r.axRuntime.SendWait(ctx, cmd); err != nil {
		slog.WarnContext(ctx, "crash recovery: failed to recover",
			"ns", rt.Ref, "from", rt.State, "event", cmd.EventName(), "err", err)
		r.putOffUnlessRefused(ctx, rt.Ref, err)
		return false
	}
	slog.InfoContext(ctx, "crash recovery: recovered", "ns", rt.Ref, "from", rt.State, "event", cmd.EventName())
	return true
}

func (r *recovery) putOffUnlessRefused(
	ctx context.Context,
	ns domain.Namespace,
	err error,
) {
	if errors.Is(err, asynxModels.ErrValidation) {
		return
	}
	r.putOff(ctx, ns, fmt.Errorf("recover %s: %w", ns, err))
}

func idOf(
	run *domainRuntime.Execution,
) string {
	if run == nil {
		return ""
	}
	return run.ID
}

func hadInterface(
	rt domainRuntime.ArrowRuntime,
) bool {
	wasOpen := rt.Execution != nil && rt.Execution.Surface != nil
	isKnown := rt.Process != nil && rt.Process.HasInterface
	return wasOpen || isKnown || processOf(rt.Execution).HasInterface
}

func processOf(
	run *domainRuntime.Execution,
) *domainRuntime.Process {
	if run == nil {
		return &domainRuntime.Process{}
	}
	return &domainRuntime.Process{Family: run.Family, HasInterface: run.HasInterface()}
}
