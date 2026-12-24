package runtimeinternal

import (
	"context"
	"log/slog"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/google/uuid"

	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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

	r.beside(ctx, ns, rt)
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
	case domain.ArrowStateAbsent,
		domain.ArrowStateReady,
		domain.ArrowStateDetached,
		domain.ArrowStateRemoved,
		domain.ArrowStateOutdated:
	}
}

func (r *recovery) beside(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	if rt.SideRun == nil {
		return
	}
	r.end(ctx, ns, processOf(rt.SideRun))
	r.record(ctx, rt, runtimecmds.EndSide{
		Namespace:   ns,
		ExecutionID: rt.SideRun.ID,
		Outcome:     domainRuntime.ExecutionOutcomeCancelled,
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
	if process.StartedAt.IsZero() && process.PID > 0 && r.processes.ProcessAlive(process.PID) {
		r.record(ctx, rt, runtimecmds.RecordDetached{Namespace: ns})
		return
	}
	if rt.Execution == nil || !r.isSame(process) {
		r.interrupt(ctx, ns, rt)
		return
	}
	if process.HasInterface && r.end(ctx, ns, process) {
		r.interrupt(ctx, ns, rt)
		return
	}

	r.resumeOutput(ctx, ns, rt.Execution.Method, rt.Execution.ID)
	taken := rt
	run := *rt.Execution
	run.PID, run.StartedAt = process.PID, process.StartedAt
	taken.Execution = &run
	follow(context.WithoutCancel(ctx), taken, r.hooks, r.axRuntime, r.attacher)
	slog.InfoContext(ctx, "crash recovery: following the process again", "ns", ns, "pid", process.PID)
}

func (r *recovery) stopping(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	process := rt.Process
	if !r.isSame(process) || (process.HasInterface && r.end(ctx, ns, process)) {
		r.interrupt(ctx, ns, rt)
		return
	}

	executionID := r.resumeOutput(ctx, ns, domain.MethodExecute, "")
	if executionID == "" {
		executionID = uuid.NewString()
	}
	r.record(ctx, rt, runtimecmds.RecoverInterrupted{Namespace: ns})
	r.record(ctx, rt, runtimecmds.AdoptProcess{
		Namespace:    ns,
		ExecutionID:  executionID,
		PID:          process.PID,
		StartedAt:    process.StartedAt,
		HasInterface: process.HasInterface,
	})
}

func (r *recovery) lifecycle(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	process := processOf(rt.Execution)
	if process.HasInterface {
		r.end(ctx, ns, process)
	}
	r.interrupt(ctx, ns, rt)
}

func (r *recovery) interrupt(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
) {
	r.record(ctx, rt, runtimecmds.RecoverInterrupted{Namespace: ns})
	if hadInterface(rt) && r.hooks.CloseSurface != nil {
		r.hooks.CloseSurface(ns)
	}
}

func (r *recovery) end(
	ctx context.Context,
	ns domain.Namespace,
	process *domainRuntime.Process,
) bool {
	if !r.isSame(process) {
		return true
	}
	if err := r.processes.EndProcess(ctx, process.PID); err != nil {
		slog.WarnContext(ctx, "crash recovery: a process that was left behind can't be ended",
			"ns", ns, "pid", process.PID, "err", err)
		return false
	}
	slog.InfoContext(ctx, "crash recovery: ended a process that was left behind", "ns", ns, "pid", process.PID)
	return true
}

func (r *recovery) isSame(
	process *domainRuntime.Process,
) bool {
	known := process != nil && process.PID > 0 && !process.StartedAt.IsZero()
	return known && r.processes.IsSameProcess(process.PID, process.StartedAt)
}

func (r *recovery) resumeOutput(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	executionID string,
) string {
	if r.resume == nil {
		return executionID
	}
	return r.resume(ctx, ns, method, executionID)
}

func (r *recovery) record(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	cmd asynxModels.Command[domainRuntime.ArrowRuntime],
) {
	if _, err := r.axRuntime.SendWait(ctx, cmd); err != nil {
		slog.WarnContext(ctx, "crash recovery: failed to recover",
			"ns", rt.Ref, "from", rt.State, "event", cmd.EventName(), "err", err)
		return
	}
	slog.InfoContext(ctx, "crash recovery: recovered", "ns", rt.Ref, "from", rt.State, "event", cmd.EventName())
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
	return &domainRuntime.Process{PID: run.PID, StartedAt: run.StartedAt, HasInterface: run.HasInterface()}
}
