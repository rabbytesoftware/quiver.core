package wizard

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/reach"
)

func (w *wizard) perform(
	ctx context.Context,
	req RunRequest,
	exec *models.ExecutionImpl,
) {
	if req.Method == domain.MethodStop {
		w.stop(ctx, req, exec)
		return
	}
	w.finish(req, exec, w.runSteps(ctx, req, w.targetOf(req.Process), exec))
}

func (w *wizard) finish(
	req RunRequest,
	exec *models.ExecutionImpl,
	outcome domainRuntime.ExecutionOutcome,
) {
	exec.Finish(outcome)
	w.running.CompareAndDelete(req.ID, exec)
}

func (w *wizard) note(
	req RunRequest,
	exec *models.ExecutionImpl,
) {
	if req.ID == "" {
		return
	}
	w.running.Store(req.ID, exec)
}

func (w *wizard) targetOf(
	process domainRuntime.Process,
) models.Target {
	if !process.IsIdentified() {
		return nil
	}
	return reach.New(w.runtime.Program(process))
}

func (w *wizard) stop(
	ctx context.Context,
	req RunRequest,
	exec *models.ExecutionImpl,
) {
	found, _ := w.running.Load(req.Stops)
	stopped, _ := found.(*models.ExecutionImpl)
	w.finish(req, exec, w.stopping.Stop(ctx, req, stopped, exec))
	if stopped != nil {
		tellVerdict(ctx, stopped, exec)
	}
}

func tellVerdict(
	ctx context.Context,
	stopped *models.ExecutionImpl,
	stop *models.ExecutionImpl,
) {
	if stop.Left() == nil || stop.AwaitSaved(ctx) != nil || ctx.Err() != nil {
		stopped.Uphold()
		return
	}
	stopped.Lift()
}
