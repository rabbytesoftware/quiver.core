package beside

import (
	"fmt"

	asynxModels "github.com/char2cs/asynx/models"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func RequireNothing(
	op string,
	current *domainRuntime.ArrowRuntime,
) error {
	if current.SideRun != nil {
		return fmt.Errorf("%s: %w: %w", op, apperrors.NewMethodRunning(current.SideRun.Method), asynxModels.ErrValidation)
	}
	return nil
}
