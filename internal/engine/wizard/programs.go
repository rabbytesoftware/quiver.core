package wizard

import (
	"context"
	"fmt"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/sighting"
)

type Programs interface {
	Attach(
		ctx context.Context,
		process domainRuntime.Process,
	) Execution
	Detect(
		ctx context.Context,
		requests []DetectRequest,
	) ([]Detection, error)
	EndProcess(
		ctx context.Context,
		process domainRuntime.Process,
	) error
}

func (w *wizard) Attach(
	ctx context.Context,
	process domainRuntime.Process,
) Execution {
	exec := models.NewExecution(1)
	program := w.runtime.Program(process)
	if !w.work.Go(ctx, func(
		ctx context.Context,
	) {
		follow(ctx, program, exec)
	}) {
		exec.Release()
	}
	return exec
}

func follow(
	ctx context.Context,
	program wizrt.Program,
	exec *models.ExecutionImpl,
) {
	moved := func(
		process domainRuntime.Process,
	) {
		exec.Emit(Event{Kind: EventKindPID, Process: process})
	}
	if !program.Follow(ctx, attachPoll, moved) {
		exec.Release()
		return
	}
	exec.Finish(domainRuntime.ExecutionOutcomeUnknown)
}

func (w *wizard) EndProcess(
	ctx context.Context,
	process domainRuntime.Process,
) error {
	return w.runtime.End(ctx, process, endPatience)
}

func (w *wizard) Detect(
	ctx context.Context,
	requests []DetectRequest,
) ([]Detection, error) {
	if len(requests) == 0 {
		return nil, nil
	}
	running, err := w.runtime.Running(ctx)
	if err != nil {
		return nil, fmt.Errorf("wizard: detect: %w", err)
	}

	var found []Detection
	for _, request := range requests {
		found = w.appendDetection(ctx, found, running, request)
	}
	return found, nil
}

func (w *wizard) appendDetection(
	ctx context.Context,
	found []Detection,
	running []wizrt.Entry,
	request DetectRequest,
) []Detection {
	program, ok := sighting.Sighting(running, w.shelf.Programs(ctx, request.WorkDir, request.Desktop), w.shelf.Former(request.WorkDir))
	if !ok {
		return found
	}
	return append(found, Detection{Namespace: request.Namespace, Process: domainRuntime.Process{
		Family: domainRuntime.Family{ProcessID: program.ProcessID},
	}})
}
