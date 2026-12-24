package runtimeinternal

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	asynxModels "github.com/char2cs/asynx/models"

	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/stop"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/readfault"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

const (
	theFirst = 1
	theLast  = 0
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
	process, isRecognised := r.recognised(ctx, ns, rt, pid)
	if !isRecognised {
		r.detach(ctx, ns, rt)
		return
	}
	again := func(ctx context.Context) { r.recognise(ctx, ns, rt, pid) }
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

func (r *recoverer) recognised(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
	pid int,
) (domainRuntime.Process, bool) {
	if rt.Execution == nil || isOfAStopStep(*rt.Execution) {
		return domainRuntime.Process{}, false
	}
	written, err := r.writtenAt(ctx, ns)
	if err != nil {
		slog.WarnContext(ctx, "crash recovery: when the row was written isn't known", "ns", ns, "err", err)
		return domainRuntime.Process{}, false
	}
	return r.processes.Recognise(ctx, wizardPkg.RecogniseRequest{PID: pid, WorkDir: rt.Execution.WorkDir, Before: written})
}

func isOfAStopStep(
	run domainRuntime.Execution,
) bool {
	return run.Method == domain.MethodStop && slices.ContainsFunc(run.Steps, func(
		progress domainRuntime.StepProgress,
	) bool {
		return progress.Step.Type() == domainStep.StepTypeRun && progress.Status != domainRuntime.StepStatusPending
	})
}

func (r *recoverer) writtenAt(
	ctx context.Context,
	ns domain.Namespace,
) (at time.Time, err error) {
	err = r.axRuntime.Replay(ctx, ns.String(), theFirst, theLast, func(
		_ context.Context,
		evt asynxModels.Event[domainRuntime.ArrowRuntime],
	) {
		at = evt.OccurredAt
	})
	if err != nil {
		return time.Time{}, fmt.Errorf("crash recovery: events of %s: %w", ns, err)
	}
	return at, nil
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
