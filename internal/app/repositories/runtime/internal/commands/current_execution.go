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
	if current == nil || current.Ref == "" {
		return fmt.Errorf("%s: %w", op, asynxModels.ErrValidation)
	}
	if current.Execution == nil || current.Execution.ID != executionID {
		return fmt.Errorf("%s: %w: %w", op, apperrors.ErrExecutionSuperseded, asynxModels.ErrValidation)
	}
	return nil
}
