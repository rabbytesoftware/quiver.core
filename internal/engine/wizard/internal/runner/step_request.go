package runner

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

const restPatience = 30 * time.Second

func (r *runner) stepRequest(
	req models.RunRequest,
	target models.Target,
	emit func(
		models.Event,
	),
) wizstep.Request {
	return wizstep.Request{
		NSKey:   req.Namespace.String(),
		WorkDir: req.WorkDir,
		Vars:    req.Variables,
		OSArch:  domain.CurrentOS(),
		Target:  target,
		Output:  req.Output.File,
		Emit:    emit,
		Placed: func(ctx context.Context) []string {
			return r.shelf.Expected(ctx, req.WorkDir, desktopOf(req.Steps))
		},
		Patience: patienceOf(req.Method),
	}
}

func patienceOf(
	method string,
) time.Duration {
	if method == domain.MethodExecute {
		return 0
	}
	return restPatience
}

func desktopOf(
	steps []domainstep.Step,
) []domain.ExposeEntry {
	var entries []domain.ExposeEntry
	for _, s := range steps {
		expose, isExpose := s.(domainstep.ExposeStep)
		if !isExpose || expose.Kind != string(domain.ExposeKindDesktop) {
			continue
		}
		entries = append(entries, domain.ExposeEntry{Name: expose.Name, Path: expose.Path})
	}
	return entries
}
