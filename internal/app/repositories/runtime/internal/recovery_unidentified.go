package runtimeinternal

import (
	"context"
	"log/slog"
	"slices"

	asynxModels "github.com/char2cs/asynx/models"

	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/stop"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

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

func (r *recovery) whose(
	ctx context.Context,
	ns domain.Namespace,
	rt domainRuntime.ArrowRuntime,
	pid int,
) (domainRuntime.Process, wizardPkg.Recognition) {
	recorded, err := recordedAt(ctx, r.axRuntime, ns, pid)
	if err != nil {
		slog.WarnContext(ctx, "crash recovery: when the number was saved isn't known", "ns", ns, "err", err)
		return domainRuntime.Process{}, wizardPkg.RecognitionStranger
	}
	process, recognition := r.processes.Recognise(ctx, wizardPkg.RecogniseRequest{PID: pid, WorkDir: folderOf(rt), Before: recorded})
	isUnsure := recognition == wizardPkg.RecognitionArrow && rt.Execution != nil && isOfAStopStep(*rt.Execution)
	if isUnsure {
		return domainRuntime.Process{}, wizardPkg.RecognitionStranger
	}
	return process, recognition
}

func folderOf(
	rt domainRuntime.ArrowRuntime,
) string {
	if rt.Execution != nil {
		return rt.Execution.WorkDir
	}
	if rt.Process == nil || len(rt.Process.Own) == 0 {
		return ""
	}
	return rt.Process.Own[0]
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
