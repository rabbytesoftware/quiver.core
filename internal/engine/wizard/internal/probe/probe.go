package probe

import (
	"context"
	"fmt"
	"os"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
)

func Check(
	req models.RunRequest,
) error {
	if len(req.Steps) == 0 {
		return fmt.Errorf("probe: no steps: %w", models.ErrVacuousProbe)
	}

	osArch := domain.CurrentOS().String()
	for i, s := range req.Steps {
		run, ok := s.(domainstep.RunStep)
		if !ok {
			continue
		}
		if run.Command.Resolve(osArch) == "" {
			return fmt.Errorf("probe step %d: empty command: %w", i, models.ErrVacuousProbe)
		}
	}

	return nil
}

func Run(
	ctx context.Context,
	req models.RunRequest,
	step func(
		ctx context.Context,
		req models.RunRequest,
		s domainstep.Step,
	) error,
) error {
	if req.WorkDir == "" {
		scratch, err := os.MkdirTemp("", "quiver-probe-*")
		if err != nil {
			return fmt.Errorf("probe: scratch directory: %w", err)
		}
		defer func() { _ = os.RemoveAll(scratch) }()
		req.WorkDir = scratch
	}

	for i, s := range req.Steps {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("probe step %d: %w", i, err)
		}
		if err := step(ctx, req, s); err != nil {
			return fmt.Errorf("probe step %d: %w", i, err)
		}
	}

	return nil
}
