package extension

import (
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type stepError struct {
	reason string
}

func newStepError(
	last *domainRuntime.Return,
) error {
	if last == nil {
		return apperrors.ErrStepFailed
	}
	failed := slices.IndexFunc(last.Steps, func(step domainRuntime.StepProgress) bool { return step.Error != nil })
	if failed < 0 {
		return apperrors.ErrStepFailed
	}
	return &stepError{reason: *last.Steps[failed].Error}
}

func (e *stepError) Error() string {
	return apperrors.ErrStepFailed.Error() + ": " + e.reason
}

func (e *stepError) Unwrap() error {
	return apperrors.ErrStepFailed
}
