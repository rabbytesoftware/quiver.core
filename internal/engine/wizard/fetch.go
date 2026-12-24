package wizard

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
	stepdownload "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/download"
)

func (w *wizard) Fetch(
	ctx context.Context,
	req RunRequest,
	report func(progress downloadjob.Progress),
) error {
	return stepdownload.FetchAhead(ctx, aheadOf(req), req.Steps, report)
}

func (w *wizard) FetchSize(
	ctx context.Context,
	req RunRequest,
) (downloadjob.Size, error) {
	return stepdownload.SizeAhead(ctx, aheadOf(req), req.Steps)
}

func aheadOf(
	req RunRequest,
) wizstep.Request {
	return wizstep.Request{
		NSKey:   req.Namespace.String(),
		WorkDir: req.WorkDir,
		Vars:    req.Variables,
		OSArch:  domain.CurrentOS(),
		Holding: req.Holding,
	}
}
