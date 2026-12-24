package launch

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/google/uuid"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/stop"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (l *launch) BeginStop(
	ctx context.Context,
	ns domain.Namespace,
) error {
	return l.inTurn(ctx, ns, "begin stop", func() error { return l.stop(ctx, ns) })
}

func (l *launch) stop(
	ctx context.Context,
	ns domain.Namespace,
) error {
	resolved, err := l.assembleStop(ctx, ns)
	stepsSkipped := errors.Is(err, apperrors.ErrWorkDirUnavailable)
	if stepsSkipped {
		slog.WarnContext(ctx, "begin stop: the stop steps can't run, so the program is asked to quit instead", "ns", ns, "err", err)
	}
	if stepsSkipped || errors.Is(err, apperrors.ErrMethodNotFound) {
		resolved, err = assembler.ResolvedExecution{}, nil
	}
	if err != nil {
		return fmt.Errorf("begin stop: %w", err)
	}
	err = l.sendAgain(ctx, stop.Begin{
		Namespace:    ns,
		ExecutionID:  uuid.NewString(),
		Steps:        resolved.Steps,
		StepsSkipped: stepsSkipped,
		Variables:    resolved.Variables,
		WorkDir:      resolved.WorkDir,
	})
	if errors.Is(err, asynxModels.ErrValidation) {
		return l.stateViolation(ctx, "stop", ns)
	}
	if errors.Is(err, asynxModels.ErrPipelineFailed) {
		return apperrors.ErrStateViolation
	}
	return err
}

func (l *launch) assembleStop(
	ctx context.Context,
	ns domain.Namespace,
) (assembler.ResolvedExecution, error) {
	resolved, err := l.assembler.Assemble(ctx, ns, domain.MethodStop, nil)
	if !errors.Is(err, apperrors.ErrWorkDirUnavailable) {
		return resolved, err
	}
	current, readErr := l.axRuntime.Get(ctx, ns.String())
	hasRecorded := readErr == nil && current.Execution != nil && current.Execution.WorkDir != ""
	if !hasRecorded {
		return resolved, err
	}
	slog.WarnContext(ctx, "begin stop: stopping in the folder the run began in", "ns", ns, "err", err)
	return l.assembler.Assemble(ctx, ns, domain.MethodStop, nil, assembler.WithRecorded(*current.Execution))
}
