package launch

import (
	"context"
	"errors"
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/google/uuid"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func (l *launch) BeginStop(
	ctx context.Context,
	ns domain.Namespace,
) error {
	resolved, err := l.assembler.Assemble(ctx, ns, domain.MethodStop, nil, refusedBy(runtimecmds.BeginStop{}.Validate))
	if errors.Is(err, apperrors.ErrMethodNotFound) {
		resolved, err = assembler.ResolvedExecution{Steps: quitSteps()}, nil
	}
	if errors.Is(err, asynxModels.ErrValidation) {
		return l.stateViolation(ctx, "stop", ns)
	}
	if err != nil {
		return fmt.Errorf("begin stop: %w", err)
	}
	err = l.sendAgain(ctx, runtimecmds.BeginStop{
		Namespace:   ns,
		ExecutionID: uuid.NewString(),
		Steps:       resolved.Steps,
		Variables:   resolved.Variables,
		WorkDir:     resolved.WorkDir,
	})
	if errors.Is(err, asynxModels.ErrValidation) {
		return l.stateViolation(ctx, "stop", ns)
	}
	if errors.Is(err, asynxModels.ErrPipelineFailed) {
		return apperrors.ErrStateViolation
	}
	return err
}

func quitSteps() []domainStep.Step {
	return []domainStep.Step{domainStep.NewSignalStep("Stop", domainStep.SignalKindGraceful, "", false)}
}
