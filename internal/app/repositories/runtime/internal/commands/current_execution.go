package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func requireCurrentExecution(
	op string,
	current *domainRuntime.ArrowRuntime,
	executionID string,
) error {
	if err := requireRun(op, current, executionID); err != nil {
		return err
	}
	if current.Execution.ID != executionID {
		return superseded(op)
	}
	return nil
}

func requireRun(
	op string,
	current *domainRuntime.ArrowRuntime,
	executionID string,
) error {
	if current == nil || current.Ref == "" {
		return fmt.Errorf("%s: %w", op, asynxModels.ErrValidation)
	}
	if current.Run(executionID) == nil {
		return superseded(op)
	}
	return nil
}

func superseded(
	op string,
) error {
	return fmt.Errorf("%s: %w: %w", op, apperrors.ErrExecutionSuperseded, asynxModels.ErrValidation)
}
