package wizard

import (
	"context"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
)

func isHalted(
	exec *models.ExecutionImpl,
) bool {
	select {
	case <-exec.Halted():
		return true
	default:
		return false
	}
}

func (w *wizard) executeUntilHalted(
	ctx context.Context,
	req RunRequest,
	target models.Target,
	s domainstep.Step,
	exec *models.ExecutionImpl,
) (isCut bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if s.Type() != domainstep.StepTypeRun {
		go cancelWhenHalted(ctx, cancel, exec.Halted())
	}
	sr := w.stepRequest(req, target, exec.Emit)
	sr.Record = exec.Record
	err = w.executeStep(ctx, sr, s)
	return ctx.Err() != nil, err
}

func cancelWhenHalted(
	ctx context.Context,
	cancel context.CancelFunc,
	halted <-chan struct{},
) {
	select {
	case <-ctx.Done():
	case <-halted:
		cancel()
	}
}
