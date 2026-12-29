package wizard

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

type Programs interface {
	Attach(
		ctx context.Context,
		process domainRuntime.Process,
	) Execution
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
