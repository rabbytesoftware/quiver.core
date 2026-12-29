package wizard

import (
	"context"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/reach"
)

func (w *wizard) perform(
	ctx context.Context,
	req RunRequest,
	exec *models.ExecutionImpl,
) {
	exec.Finish(w.runSteps(ctx, req, w.targetOf(req.Process), exec))
}

func (w *wizard) targetOf(
	process domainRuntime.Process,
) models.Target {
	if !process.IsIdentified() {
		return nil
	}
	return reach.New(w.runtime.Program(process))
}
