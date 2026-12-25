package runtimeinternal

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/later"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/savednumber"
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
	_, err := axRuntime.Subscribe(asynx.Topic("runtime.*"), func(
		_ context.Context,
		evt asynxModels.Event[domainRuntime.ArrowRuntime],
	) {
		hooks.stateChanged(domain.Namespace(evt.AggregateID))
	})
	if err != nil {
		return fmt.Errorf("runtime: state subscription: %w", err)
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
		Holding:   run.Holding,
	}
	if run.Method == domain.MethodStop {
		request.Process, request.Stops = toStop(rt)
		request.Recorded = recordedFor(ctx, axRuntime, rt.Ref, request.Process)
	}
	release := openPrintout(ctx, hooks, run.ID, &request)
	doing, over := hooks.begin(ctx, run.JobID)
	start := func(request wizardPkg.RunRequest) wizardPkg.Execution { return w.Start(doing, request) }
	exec := start(request)
	hooks.portsMayChange(ctx, rt.Ref)

	drainRun := func(ctx context.Context) {
		defer over()
		defer hooks.portsMayChange(ctx, request.Namespace)
		superviseExecution(ctx, exec, request, run.ID, hooks, w, start, axRuntime, release)
	}
	if wizardPkg.EndsWithCore(request) {
		drainRun = toItsEnd(drainRun)
	}
	if hooks.Drains.Go(ctx, drainRun) {
		return
	}
	over()
	if isOver(exec) {
		release()
	}
}

func recordedFor(
	ctx context.Context,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
	process domainRuntime.Process,
) time.Time {
	if process.IsIdentified() || process.PID <= 0 {
		return time.Time{}
	}
	at, err := savednumber.SavedAt(ctx, axRuntime, ns, process.PID)
	if err != nil {
		slog.WarnContext(ctx, "runtime: when the number was saved isn't known", "ns", ns, "err", err)
	}
	return at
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
	sheet := hooks.Printout.Open(ctx, request.Namespace, request.Method, executionID)
	request.Output = wizardPkg.Output(sheet)
	return func() {
		_ = sheet.File.Close()
		closePrintout(ctx, hooks, request.Namespace, request.Method, executionID)
	}
}

func closePrintout(
	ctx context.Context,
	hooks CatalogHooks,
	ns domain.Namespace,
	method string,
	executionID string,
) {
	if hooks.Printout == nil {
		return
	}
	hooks.Printout.Close(ctx, ns, method, executionID)
}

func follow(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
	process domainRuntime.Process,
	hooks CatalogHooks,
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	w attacher,
) {
	ctx, run := later.WithoutTurn(ctx), *rt.Execution
	if hooks.Printout != nil {
		hooks.Printout.Resume(ctx, rt.Ref, run.Method, run.ID)
	}
	exec := w.Attach(ctx, process)
	hooks.portsMayChange(ctx, rt.Ref)
	d := drain{
		axRuntime:   axRuntime,
		hooks:       hooks,
		ns:          rt.Ref,
		executionID: run.ID,
		method:      run.Method,
		workDir:     run.WorkDir,
		attacher:    w,
		release:     func() { closePrintout(ctx, hooks, rt.Ref, run.Method, run.ID) },
	}
	hooks.Drains.Go(ctx, func(context.Context) { d.adopted(ctx, exec) })
}
