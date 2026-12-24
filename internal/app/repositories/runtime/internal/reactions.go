package runtimeinternal

import (
	"context"
	"fmt"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func RegisterReactions(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	hooks CatalogHooks,
	w wizardPkg.Wizard,
) error {
	if _, err := axRuntime.Subscribe(asynx.Topic("runtime.begun.*"), func(
		ctx context.Context,
		evt asynxModels.Event[domainRuntime.ArrowRuntime],
	) {
		onBegun(ctx, evt.Aggregate, hooks, axRuntime, w)
	}); err != nil {
		return fmt.Errorf("runtime: runtime.begun subscription: %w", err)
	}

	return nil
}

func onBegun(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	hooks CatalogHooks,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w wizardPkg.Wizard,
) {
	if rt.Execution == nil || w == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	if !rt.Execution.StartedAt.IsZero() {
		follow(ctx, rt, hooks, axRuntime, w)
		return
	}

	run := *rt.Execution
	request := wizardPkg.RunRequest{
		Namespace: rt.Ref,
		Method:    run.Method,
		Steps:     stepsFromProgress(run.Steps),
		Variables: run.Variables,
		WorkDir:   run.WorkDir,
		PID:       run.PID,
	}
	release := openPrintout(ctx, hooks, run.ID, &request)
	exec := w.Start(ctx, request)

	drainRun := func(ctx context.Context) {
		supervise(ctx, exec, request, run.ID, hooks, w, axRuntime, release)
	}
	if wizardPkg.EndsWithCore(request) {
		drainRun = toItsEnd(drainRun)
	}
	if !hooks.Drains.Go(ctx, drainRun) && isOver(exec) {
		release()
	}
}

func supervise(
	ctx context.Context,
	exec wizardPkg.Execution,
	request wizardPkg.RunRequest,
	executionID string,
	hooks CatalogHooks,
	w wizardPkg.Wizard,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	release func(),
) {
	if !superviseExecution(ctx, exec, request, executionID, hooks, w, axRuntime) {
		return
	}
	release()
}

func isOver(
	exec wizardPkg.Execution,
) bool {
	select {
	case <-exec.Done():
		return true
	default:
		return false
	}
}

func toItsEnd(
	run func(
		ctx context.Context,
	),
) func(
	ctx context.Context,
) {
	return func(ctx context.Context) { run(context.WithoutCancel(ctx)) }
}

func openPrintout(
	ctx context.Context,
	hooks CatalogHooks,
	executionID string,
	request *wizardPkg.RunRequest,
) func() {
	if hooks.Printout == nil {
		return func() {}
	}
	file := hooks.Printout.Open(ctx, request.Namespace, request.Method, executionID)
	request.Output = file
	return func() {
		_ = file.Close()
		hooks.Printout.Close(ctx, request.Namespace, request.Method, executionID)
	}
}

func follow(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	hooks CatalogHooks,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w attacher,
) {
	exec := w.Attach(ctx, rt.Execution.PID, rt.Execution.StartedAt)
	d := drain{
		axRuntime:   axRuntime,
		hooks:       hooks,
		ns:          rt.Ref,
		executionID: rt.Execution.ID,
		method:      rt.Execution.Method,
		processes:   w,
	}
	hooks.Drains.Go(ctx, func(context.Context) { d.adopted(ctx, exec) })
}

func stepsFromProgress(
	steps []domainRuntime.StepProgress,
) []domainStep.Step {
	result := make([]domainStep.Step, len(steps))
	for i, sp := range steps {
		result[i] = sp.Step
	}
	return result
}
