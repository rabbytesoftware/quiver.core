package runtimeinternal

import (
	"context"
	"log/slog"

	asynxModels "github.com/char2cs/asynx/models"

	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/side"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/stop"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/placement"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func (r *recovery) row(
	ctx context.Context,
	ns domain.Namespace,
) {
	if err := r.axRuntime.Preload(ctx, ns.String()); err != nil {
		return
	}
	rt, err := r.axRuntime.Get(ctx, ns.String())
	if err != nil || rt.Ref == "" {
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
	case domain.ArrowStateDetached:
		r.detached(ctx, ns, rt)
	case domain.ArrowStateAbsent,
		domain.ArrowStateReady,
		domain.ArrowStateRemoved,
		domain.ArrowStateOutdated:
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
	cancel := func(
		ctx context.Context,
	) {
		r.record(ctx, rt, side.End{
			Namespace:   ns,
			ExecutionID: rt.SideRun.ID,
			Outcome:     domainRuntime.ExecutionOutcomeCancelled,
		})
	}
	r.end(ctx, ns, processOf(rt.SideRun), cancel, cancel)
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
	if rt.Execution == nil {
		r.interrupt(ctx, ns, rt)
		return
	}
	if !r.processes.IsSameProcess(process.ProcessID) {
		r.succeed(ctx, ns, rt, *process)
		return
	}
	if !process.HasInterface {
		r.follow(ctx, rt, *process)
		return
	}
	r.end(ctx, ns, process, r.interruption(ns, rt), func(
		ctx context.Context,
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
	if !r.processes.IsSameProcess(process.ProcessID) {
		r.succeed(ctx, ns, rt, *process)
		return
	}
	if !process.HasInterface {
		r.takeBack(ctx, ns, rt)
		return
	}
	r.end(ctx, ns, process, r.interruption(ns, rt), func(
		ctx context.Context,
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
	process := processOf(rt.Execution)
	if !process.HasInterface {
		r.interrupt(ctx, ns, rt)
		return
	}
	interrupt := r.interruption(ns, rt)
	r.end(ctx, ns, process, interrupt, interrupt)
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
	recordInterruptedApp(ctx, rt, r.hooks.Placement)
	interrupted := runtimecmds.RecoverInterrupted{Namespace: ns, ExecutionID: idOf(rt.Execution)}
	if r.record(ctx, rt, interrupted) && hadInterface(rt) && r.hooks.CloseSurface != nil {
		r.hooks.CloseSurface(ns)
	}
}

func (r *recovery) end(
	ctx context.Context,
	ns domain.Namespace,
	process *domainRuntime.Process,
	gone func(ctx context.Context),
	goesOn func(ctx context.Context),
) {
	if !r.processes.IsSameProcess(process.ProcessID) {
		gone(ctx)
		return
	}
	r.hooks.Drains.Linger(context.WithoutCancel(ctx), func(
		ctx context.Context,
	) {
		then := r.ended(ctx, ns, *process, gone, goesOn)
		then(context.WithoutCancel(ctx))
		r.tellEnded(ctx)
	})
}

func (r *recovery) tellEnded(
	ctx context.Context,
) {
	<-r.recovered
	if ctx.Err() != nil {
		return
	}
	r.endedLate(context.WithoutCancel(ctx))
}

func (r *recovery) ended(
	ctx context.Context,
	ns domain.Namespace,
	process domainRuntime.Process,
	gone func(ctx context.Context),
	goesOn func(ctx context.Context),
) func(ctx context.Context) {
	if err := r.processes.EndProcess(ctx, process); err != nil {
		slog.WarnContext(ctx, "crash recovery: a process that was left behind can't be ended",
			"ns", ns, "pid", process.PID, "err", err)
		return goesOn
	}
	slog.InfoContext(ctx, "crash recovery: ended a process that was left behind", "ns", ns, "pid", process.PID)
	return gone
}

func (r *recovery) record(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
) bool {
	if _, err := r.axRuntime.SendWait(ctx, cmd); err != nil {
		slog.WarnContext(ctx, "crash recovery: failed to recover",
			"ns", rt.Ref, "from", rt.State, "event", cmd.EventName(), "err", err)
		return false
	}
	slog.InfoContext(ctx, "crash recovery: recovered", "ns", rt.Ref, "from", rt.State, "event", cmd.EventName())
	return true
}

func (r *recovery) isUnidentified(
	process *domainRuntime.Process,
) bool {
	return !process.IsIdentified() && process.PID > 0 && r.processes.IsTaken(process.PID)
}

func (r *recovery) recognise(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
	pid int,
) {
	process, recognition := r.whose(ctx, ns, rt, pid)
	switch recognition {
	case wizardPkg.RecognitionNobody:
		r.interrupt(ctx, ns, rt)
	case wizardPkg.RecognitionStranger:
		r.record(ctx, rt, runtimecmds.RecordDetached{Namespace: ns})
	case wizardPkg.RecognitionArrow:
		r.takeUp(ctx, ns, rt, process)
	}
}

func (r *recovery) succeed(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
	process domainRuntime.Process,
) {
	next, isThere := r.processes.Successor(ctx, process)
	if !isThere {
		r.interrupt(ctx, ns, rt)
		return
	}
	r.takeUp(ctx, ns, rt, next)
}

func (r *recovery) takeUp(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
	process domainRuntime.Process,
) {
	if !r.record(ctx, rt, identifying(ns, rt, process)) {
		return
	}
	known, err := r.axRuntime.Get(ctx, ns.String())
	if err != nil {
		slog.WarnContext(ctx, "crash recovery: read the row again", "ns", ns, "err", err)
		return
	}
	r.running(ctx, ns, known)
}

func (r *recovery) detached(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	if rt.Process == nil || rt.Process.IsIdentified() {
		return
	}
	_, recognition := r.whose(ctx, ns, rt, rt.Process.PID)
	if recognition == wizardPkg.RecognitionNobody {
		r.interrupt(ctx, ns, rt)
	}
}

func identifying(
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
	process domainRuntime.Process,
) asynxModels.Command[domainRuntime.ArrowRuntime] {
	if rt.State == domain.ArrowStateStopping {
		return stop.TakeBack{Namespace: ns, Recognised: &process}
	}
	return runtimecmds.RecordPID{Namespace: ns, ExecutionID: rt.Execution.ID, Process: process}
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
