package wizard

import (
	"context"
	"time"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

const attachPoll = time.Second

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
	if left := program.Present(); len(left) > 0 {
		exec.Emit(Event{Kind: EventKindLeft, Left: left})
	}
	exec.Finish(domainRuntime.ExecutionOutcomeUnknown)
}
