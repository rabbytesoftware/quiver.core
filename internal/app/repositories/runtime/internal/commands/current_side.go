package commands

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func requireCurrentSide(
	op string,
	current *domainRuntime.ArrowRuntime,
	executionID string,
) error {
	if current == nil || current.SideRun == nil || current.SideRun.ID != executionID {
		return fmt.Errorf("%s: %w: %w", op, apperrors.ErrExecutionSuperseded, asynxModels.ErrValidation)
	}
	return nil
}

func requireNothingBeside(
	op string,
	current *domainRuntime.ArrowRuntime,
) error {
	if current.SideRun != nil {
		return fmt.Errorf("%s: %w: %w", op, apperrors.NewMethodRunning(current.SideRun.Method), asynxModels.ErrValidation)
	}
	return nil
}
