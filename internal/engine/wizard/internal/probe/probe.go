package probe

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
)

const MaxDuration = 30 * time.Second

func Check(
	req models.RunRequest,
) error {
	if len(req.Steps) == 0 {
		return fmt.Errorf("probe: no steps: %w", models.ErrVacuousProbe)
	}

	osArch := domain.CurrentOS().String()
	for i, s := range req.Steps {
		if err := checkStep(i, s, osArch); err != nil {
			return err
		}
	}
	return nil
}

func checkStep(
	i int,
	s domainstep.Step,
	osArch string,
) error {
	run, ok := s.(domainstep.RunStep)
	if ok && run.Command.Resolve(osArch) == "" {
		return fmt.Errorf("probe step %d: empty command: %w", i, models.ErrVacuousProbe)
	}
	return nil
}

func Probe(
	ctx context.Context,
	req models.RunRequest,
	execute ExecuteFn,
) error {
	if req.WorkDir == "" {
		return probeInScratch(ctx, req, execute)
	}
	return probeSteps(ctx, req, execute)
}

func probeInScratch(
	ctx context.Context,
	req models.RunRequest,
	execute ExecuteFn,
) error {
	scratch, err := os.MkdirTemp("", "quiver-probe-*")
	if err != nil {
		return fmt.Errorf("probe: scratch directory: %w", err)
	}
	defer removeScratch(scratch)
	req.WorkDir = scratch
	return probeSteps(ctx, req, execute)
}

func probeSteps(
	ctx context.Context,
	req models.RunRequest,
	execute ExecuteFn,
) error {
	runCtx, cancel := context.WithTimeout(ctx, MaxDuration)
	defer cancel()

	for i := range req.Steps {
		if err := probeStep(runCtx, req, i, execute); err != nil {
			return err
		}
	}
	return nil
}

func probeStep(
	ctx context.Context,
	req models.RunRequest,
	i int,
	execute ExecuteFn,
) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("probe step %d: %w", i, err)
	}
	if err := execute(ctx, req, req.Steps[i], nil); err != nil {
		return fmt.Errorf("probe step %d: %w", i, err)
	}
	return nil
}

func removeScratch(
	dir string,
) {
	if err := os.RemoveAll(dir); err != nil {
		slog.Debug("probe: scratch directory left behind", "dir", dir, "err", err)
	}
}
