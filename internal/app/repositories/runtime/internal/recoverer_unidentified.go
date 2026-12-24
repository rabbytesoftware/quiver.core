package runtimeinternal

import (
	"context"

	asynxModels "github.com/char2cs/asynx/models"

	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/stop"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/readfault"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func (r *recoverer) isUnidentified(
	process *domainRuntime.Process,
) bool {
	return !process.IsIdentified() && process.PID > 0 && r.processes.IsTaken(process.PID)
}

func (r *recoverer) recognise(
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
		r.detach(ctx, ns, rt)
	case wizardPkg.RecognitionArrow:
		r.takeUp(ctx, ns, rt, process)
	}
}

func (r *recoverer) succeed(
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

func (r *recoverer) takeUp(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
	process domainRuntime.Process,
) {
	again := func(ctx context.Context) { r.takeUp(ctx, ns, rt, process) }
	if !r.record(ctx, rt, again, identifying(ns, rt, process)) {
		return
	}
	known, err := r.axRuntime.Get(ctx, ns.String())
	if err != nil {
		r.lookAgain(ctx, ns, readfault.Of(ns, err))
		return
	}
	r.running(ctx, ns, known)
}

func (r *recoverer) detached(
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
