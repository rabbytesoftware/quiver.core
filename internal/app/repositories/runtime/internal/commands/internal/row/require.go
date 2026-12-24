package row

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func RequireAlone(
	op string,
	current *domainRuntime.ArrowRuntime,
) error {
	if current.SideRun != nil {
		return fmt.Errorf("%s: %w: %w", op, apperrors.NewMethodRunning(current.SideRun.Method), asynxModels.ErrValidation)
	}
	return nil
}

func RequireCurrent(
	op string,
	current *domainRuntime.ArrowRuntime,
	executionID string,
) error {
	if err := RequireRun(op, current, executionID); err != nil {
		return err
	}
	if current.Execution.ID != executionID {
		return Superseded(op)
	}
	return nil
}

func RequireRun(
	op string,
	current *domainRuntime.ArrowRuntime,
	executionID string,
) error {
	if current == nil || current.Ref == "" {
		return fmt.Errorf("%s: %w", op, asynxModels.ErrValidation)
	}
	if current.Run(executionID) == nil {
		return Superseded(op)
	}
	return nil
}

func Superseded(
	op string,
) error {
	return fmt.Errorf("%s: %w: %w", op, apperrors.ErrExecutionSuperseded, asynxModels.ErrValidation)
}
