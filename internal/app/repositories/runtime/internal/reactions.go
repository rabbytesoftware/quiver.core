package runtimeinternal

import (
	"context"
	"fmt"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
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
	run := *rt.Execution
	if run.IsIdentified() && run.Method != domain.MethodStop {
		follow(ctx, rt, *processOf(&run), hooks, axRuntime, w)
		return
	}

	request := wizardPkg.RunRequest{
		ID:        run.ID,
		Namespace: rt.Ref,
		Method:    run.Method,
		Steps:     run.PlannedSteps(),
		Variables: run.Variables,
		WorkDir:   run.WorkDir,
	}
	if run.Method == domain.MethodStop {
		request.Process, request.Stops = toStop(rt)
	}
	exec := w.Start(ctx, request)

	drainRun := func(ctx context.Context) {
		superviseExecution(ctx, exec, request, run.ID, hooks, w, axRuntime)
	}
	if wizardPkg.EndsWithCore(request) {
		drainRun = toItsEnd(drainRun)
	}
	hooks.Drains.Go(ctx, drainRun)
}

func toStop(
	rt domainRuntime.ArrowRuntime,
) (process domainRuntime.Process, executionID string) {
	if rt.Process != nil {
		process = *rt.Process
	}
	if rt.Execution.Stops != nil {
		executionID = rt.Execution.Stops.ID
	}
	return process, executionID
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

func follow(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	process domainRuntime.Process,
	hooks CatalogHooks,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w attacher,
) {
	run := *rt.Execution
	exec := w.Attach(ctx, process)
	d := drain{
		axRuntime:   axRuntime,
		hooks:       hooks,
		ns:          rt.Ref,
		executionID: run.ID,
		method:      run.Method,
		attacher:    w,
	}
	hooks.Drains.Go(ctx, func(context.Context) { d.execution(ctx, exec) })
}
