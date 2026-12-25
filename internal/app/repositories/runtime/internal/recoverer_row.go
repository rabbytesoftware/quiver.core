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
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/later"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/readfault"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (r *recoverer) row(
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
		r.noteNeedsLeft(rt)
	case domain.ArrowStateDetached:
		r.detached(ctx, ns, rt)
	case domain.ArrowStateReady,
		domain.ArrowStateRemoved,
		domain.ArrowStateOutdated:
	}
}

func (r *recoverer) read(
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
		r.lookAgain(ctx, ns, readfault.Of(ns, err))
		return rt, false
	}
	return rt, rt.Ref != ""
}

func (r *recoverer) lookAgain(
	ctx context.Context,
	ns domain.Namespace,
	err error,
) {
	if errors.Is(err, apperrors.ErrStateUnreadable) {
		slog.ErrorContext(ctx, "crash recovery: a row can't be read and stays as it is", "ns", ns, "err", err)
		return
	}
	slog.WarnContext(ctx, "crash recovery: a row is looked at again later", "ns", ns, "err", err)
	r.unsettled.Add(ns, err, func(ctx context.Context) { r.row(ctx, ns) })
}

func (r *recoverer) noteNeedsLeft(
	rt domainRuntime.ArrowRuntime,
) {
	if rt.NeedsLeft {
		r.goodbyes.Add(rt.Ref)
	}
}

func (r *recoverer) endBeside(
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
		r.cancelBeside(ctx, ns, rt)
	}, func(
		ctx context.Context,
		reason error,
	) {
		r.failBeside(ctx, ns, rt, reason)
	})
}

func (r *recoverer) cancelBeside(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	r.record(ctx, rt, func(ctx context.Context) { r.cancelBeside(ctx, ns, rt) }, side.End{
		Namespace:   ns,
		ExecutionID: rt.SideRun.ID,
		Outcome:     domainRuntime.ExecutionOutcomeCancelled,
	})
}

func (r *recoverer) failBeside(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
	reason error,
) {
	message := reason.Error()
	again := func(ctx context.Context) { r.failBeside(ctx, ns, rt, reason) }
	r.record(ctx, rt, again, side.Advance{
		Namespace:   ns,
		ExecutionID: rt.SideRun.ID,
		StepIndex:   rt.SideRun.StepAtWork(),
		ToStatus:    domainRuntime.StepStatusFailed,
		Error:       &message,
	}, runtimecmds.RecordUnended{Namespace: ns, Process: *processOf(rt.SideRun)}, side.End{
		Namespace:   ns,
		ExecutionID: rt.SideRun.ID,
		Outcome:     domainRuntime.ExecutionOutcomeFailed,
	})
}

func (r *recoverer) running(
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
	if rt.Execution == nil {
		r.interrupt(ctx, ns, rt)
		return
	}
	if r.processes.Living(*process) == nil {
		r.succeed(ctx, ns, rt, *process)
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

func (r *recoverer) stopping(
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
	if rt.Process == nil {
		r.interrupt(ctx, ns, rt)
		return
	}
	if r.processes.Living(*process) == nil {
		r.succeed(ctx, ns, rt, *process)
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

func (r *recoverer) takeBack(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	isTaken := r.record(ctx, rt, func(ctx context.Context) { r.takeBack(ctx, ns, rt) }, stop.TakeBack{Namespace: ns})
	if !isTaken {
		return
	}
	taken, err := r.axRuntime.Get(ctx, ns.String())
	if err != nil {
		r.lookAgain(ctx, ns, readfault.Of(ns, err))
		return
	}
	if taken.State != domain.ArrowStateRunning {
		return
	}
	r.follow(ctx, taken, *taken.Process)
}

func (r *recoverer) follow(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	process domainRuntime.Process,
) {
	follow(context.WithoutCancel(ctx), rt, process, r.hooks, r.axRuntime, r.attacher)
	slog.InfoContext(ctx, "crash recovery: following the process again", "ns", rt.Ref, "pid", process.PID)
}

func (r *recoverer) lifecycle(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	if changesFiles(rt.State) && rt.Execution != nil && rt.Execution.RanThrough() {
		r.concludeLater(ctx, rt)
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

func changesFiles(
	state domain.ArrowState,
) bool {
	return state == domain.ArrowStateInstalling ||
		state == domain.ArrowStateUpdating ||
		state == domain.ArrowStateUninstalling
}

func (r *recoverer) fail(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
	reason error,
) {
	<-r.recovered
	r.recordApp(ctx, rt, domainRuntime.ExecutionOutcomeFailed)
	message := reason.Error()
	again := func(ctx context.Context) { r.fail(ctx, ns, rt, reason) }
	isRecorded := r.record(ctx, rt, again, runtimecmds.AdvanceStep{
		Namespace:   ns,
		ExecutionID: rt.Execution.ID,
		StepIndex:   rt.Execution.StepAtWork(),
		ToStatus:    domainRuntime.StepStatusFailed,
		Error:       &message,
	}, runtimecmds.RecordUnended{Namespace: ns, Process: *processOf(rt.Execution)}, runtimecmds.EndExecution{
		Namespace:   ns,
		ExecutionID: rt.Execution.ID,
		Outcome:     domainRuntime.ExecutionOutcomeFailed,
	})
	if isRecorded {
		r.closeSurface(ns, rt)
	}
}

func (r *recoverer) interruption(
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) func(ctx context.Context) {
	return func(
		ctx context.Context,
	) {
		r.interrupt(ctx, ns, rt)
	}
}

func (r *recoverer) interrupt(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	r.recordApp(ctx, rt, domainRuntime.ExecutionOutcomeCancelled)
	interrupted := runtimecmds.RecoverInterrupted{
		Namespace:    ns,
		ExecutionID:  idOf(rt.Execution),
		IsDependency: r.dependencies[ns],
	}
	if !r.record(ctx, rt, r.interruption(ns, rt), interrupted) {
		return
	}
	r.closeSurface(ns, rt)
	if r.dependencies[ns] && rt.State == domain.ArrowStateUninstalling {
		r.markUninstalled(ctx, ns)
		r.goodbyes.Add(ns)
	}
}

func (r *recoverer) closeSurface(
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	if !hadInterface(rt) || r.hooks.CloseSurface == nil {
		return
	}
	r.hooks.CloseSurface(ns)
}

func (r *recoverer) markUninstalled(
	ctx context.Context,
	ns domain.Namespace,
) {
	if r.hooks.MarkUninstalled == nil {
		return
	}
	again := func(ctx context.Context) { r.markUninstalled(ctx, ns) }
	r.putOffUnlessRefused(ctx, ns, r.hooks.MarkUninstalled(ctx, ns), again)
}

func (r *recoverer) end(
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
	r.hooks.Drains.Linger(later.WithoutTurn(context.WithoutCancel(ctx)), func(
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

func (r *recoverer) tellEnded(
	ctx context.Context,
) {
	<-r.recovered
	if ctx.Err() != nil {
		return
	}
	r.tellTakenAway(context.WithoutCancel(ctx))
	r.endedLate(context.WithoutCancel(ctx))
}

func (r *recoverer) endLeft(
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

func (r *recoverer) detach(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	r.record(ctx, rt, func(ctx context.Context) { r.detach(ctx, ns, rt) }, runtimecmds.RecordDetached{Namespace: ns})
}

func (r *recoverer) record(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	again func(
		ctx context.Context,
	),
	cmds ...asynxModels.Command[domainRuntime.ArrowRuntime],
) (isRecorded bool) {
	for _, cmd := range cmds {
		err := r.send(ctx, rt, cmd)
		if r.putOffUnlessRefused(ctx, rt.Ref, err, again) {
			return false
		}
		isRecorded = err == nil
	}
	return isRecorded
}

func (r *recoverer) send(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
) error {
	if err := r.sent(ctx, cmd); err != nil {
		return fmt.Errorf("write %s of a row that was %s: %w", cmd.EventName(), rt.State, err)
	}
	slog.InfoContext(ctx, "crash recovery: recovered", "ns", rt.Ref, "from", rt.State, "event", cmd.EventName())
	return nil
}

func (r *recoverer) sent(
	ctx context.Context,
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
) error {
	if later.HoldsTurn(ctx) {
		return SendRetryingConflicts(ctx, r.axRuntime, cmd)
	}
	_, err := r.axRuntime.SendWait(ctx, cmd)
	return err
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
