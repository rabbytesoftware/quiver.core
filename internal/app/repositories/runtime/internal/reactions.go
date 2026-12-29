package runtimeinternal

import (
	"context"
	"fmt"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func RegisterReactions(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	hooks CatalogHooks,
	w wizardPkg.Wizard,
	tryAddDrain func(method string) (func(), bool),
) error {
	if _, err := axRuntime.Subscribe(asynx.Topic("runtime.begun.*"), func(
		ctx context.Context,
		evt asynxModels.Event[domainRuntime.ArrowRuntime],
	) {
		onBegun(ctx, evt, hooks, axRuntime, w, tryAddDrain)
	}); err != nil {
		return fmt.Errorf("runtime: runtime.begun subscription: %w", err)
	}
	_, err := axRuntime.Subscribe(asynx.Topic("runtime.*"), func(
		ctx context.Context,
		evt asynxModels.Event[domainRuntime.ArrowRuntime],
	) {
		hooks.rowSaved(ctx, domain.Namespace(evt.AggregateID), evt.Aggregate)
	})
	if err != nil {
		return fmt.Errorf("runtime: state subscription: %w", err)
	}
	return nil
}

func onBegun(
	ctx context.Context,
	evt asynxModels.Event[domainRuntime.ArrowRuntime],
	hooks CatalogHooks,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w wizardPkg.Wizard,
	tryAddDrain func(method string) (func(), bool),
) {
	rt := evt.Aggregate
	if rt.Execution == nil {
		return
	}
	if w == nil {
		return
	}

	request := requestOf(rt)
	exec := w.Start(context.WithoutCancel(ctx), request)
	superviseInBackground(context.WithoutCancel(ctx), exec, request, rt.Execution.ID, hooks, w, axRuntime, tryAddDrain)
}

func requestOf(
	rt domainRuntime.ArrowRuntime,
) wizardPkg.RunRequest {
	return wizardPkg.RunRequest{
		Namespace: rt.Ref,
		Method:    rt.Execution.Method,
		Steps:     stepsFromProgress(rt.Execution.Steps),
		Variables: rt.Execution.Variables,
		WorkDir:   rt.Execution.WorkDir,
		PID:       rt.Execution.PID,
		StartedAt: rt.Execution.StartedAt,
	}
}

func superviseInBackground(
	ctx context.Context,
	exec wizardPkg.Execution,
	request wizardPkg.RunRequest,
	executionID string,
	hooks CatalogHooks,
	w wizardPkg.Wizard,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	tryAddDrain func(method string) (func(), bool),
) {
	done, ok := tryAddDrain(request.Method)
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
