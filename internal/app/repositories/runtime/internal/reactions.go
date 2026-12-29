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
	tryAddDrain func(endsWithCore bool) (func(), bool),
) error {
	if _, err := axRuntime.Subscribe(asynx.Topic("runtime.begun.*"), func(
		ctx context.Context,
		evt asynxModels.Event[domainRuntime.ArrowRuntime],
	) {
		onBegun(ctx, evt, hooks, axRuntime, w, tryAddDrain)
	}); err != nil {
		return fmt.Errorf("runtime: runtime.begun subscription: %w", err)
	}
	if _, err := axRuntime.Subscribe(asynx.Topic("runtime.begun_beside.*"), func(
		ctx context.Context,
		evt asynxModels.Event[domainRuntime.ArrowRuntime],
	) {
		onBegunBeside(ctx, evt, hooks, axRuntime, w, tryAddDrain)
	}); err != nil {
		return fmt.Errorf("runtime: runtime.begun_beside subscription: %w", err)
	}

	return nil
}

func onBegun(
	ctx context.Context,
	evt asynxModels.Event[domainRuntime.ArrowRuntime],
	hooks CatalogHooks,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w wizardPkg.Wizard,
	tryAddDrain func(endsWithCore bool) (func(), bool),
) {
	rt := evt.Aggregate
	if rt.Execution == nil {
		return
	}
	if w == nil {
		return
	}
	if rt.Execution.WasOpenedByHand() {
		recoverRunning(ctx, rt, hooks, w, axRuntime, tryAddDrain)
		return
	}

	request := requestOf(rt)
	request.Secrets = secretsOf(ctx, rt, hooks)
	exec := w.Start(context.WithoutCancel(ctx), request)
	superviseInBackground(context.WithoutCancel(ctx), exec, request, rt.Execution.ID, hooks, w, axRuntime, tryAddDrain)
}

func secretsOf(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	hooks CatalogHooks,
) []string {
	if hooks.IsSensitive == nil {
		return nil
	}
	return rt.ValuesOf(hooks.IsSensitive(ctx, rt.Ref))
}

func onBegunBeside(
	ctx context.Context,
	evt asynxModels.Event[domainRuntime.ArrowRuntime],
	hooks CatalogHooks,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w wizardPkg.Wizard,
	tryAddDrain func(endsWithCore bool) (func(), bool),
) {
	run := evt.Aggregate.Execution
	if w == nil || run == nil || run.Beside == nil {
		return
	}
	outlasting := context.WithoutCancel(ctx)
	request := requestBeside(evt.Aggregate)
	request.Secrets = secretsOf(ctx, evt.Aggregate, hooks)
	exec := w.Start(outlasting, request)
	superviseInBackground(outlasting, exec, request, run.Beside.ID, hooks, w, axRuntime, tryAddDrain)
}

func requestBeside(
	rt domainRuntime.ArrowRuntime,
) wizardPkg.RunRequest {
	arrow, beside := rt.Execution, rt.Execution.Beside
	return wizardPkg.RunRequest{
		ID:        beside.ID,
		Beside:    arrow.ID,
		Namespace: rt.Ref,
		Method:    beside.Method,
		Steps:     stepsFromProgress(beside.Steps),
		Variables: beside.Variables,
		WorkDir:   beside.WorkDir,
		PID:       arrow.PID,
		StartedAt: arrow.StartedAt,
	}
}

func requestOf(
	rt domainRuntime.ArrowRuntime,
) wizardPkg.RunRequest {
	return wizardPkg.RunRequest{
		ID:        rt.Execution.ID,
		Stops:     stoppedBy(rt.Execution),
		Namespace: rt.Ref,
		Method:    rt.Execution.Method,
		Steps:     stepsFromProgress(rt.Execution.Steps),
		Variables: rt.Execution.Variables,
		WorkDir:   rt.Execution.WorkDir,
		PID:       rt.Execution.PID,
		StartedAt: rt.Execution.StartedAt,
	}
}

func stoppedBy(
	run *domainRuntime.Execution,
) string {
	if run.Stopping == nil {
		return ""
	}
	return run.Stopping.ID
}

func superviseInBackground(
	ctx context.Context,
	exec wizardPkg.Execution,
	request wizardPkg.RunRequest,
	executionID string,
	hooks CatalogHooks,
	w wizardPkg.Wizard,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	tryAddDrain func(endsWithCore bool) (func(), bool),
) {
	done, ok := tryAddDrain(wizardPkg.IsOneShotMethod(request.Method) || request.Beside != "")
	if !ok {
		return
	}
	go func() {
		defer done()
		superviseExecution(ctx, exec, request, executionID, hooks, w, axRuntime)
	}()
}

func stepsFromProgress(steps []domainRuntime.StepProgress) []domainStep.Step {
	result := make([]domainStep.Step, len(steps))
	for i, sp := range steps {
		result[i] = sp.Step
	}
	return result
}
