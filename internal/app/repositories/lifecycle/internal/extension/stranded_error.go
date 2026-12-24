package extension

import (
	"fmt"
	"slices"
	"strings"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
)

type StrandedError struct {
	extensions []string
	problems   []extensionfit.Problem
}

func (e *StrandedError) with(
	extension domain.Namespace,
	problems []extensionfit.Problem,
) *StrandedError {
	if len(problems) == 0 {
		return e
	}
	return &StrandedError{
		extensions: append(slices.Clone(e.extensions), extension.String()),
		problems:   slices.Concat(e.problems, problems),
	}
}

func (e *StrandedError) Error() string {
	return fmt.Sprintf("%s: %s", apperrors.ErrExtensionNotAccepted, strings.Join(e.extensions, ", "))
}

func (e *StrandedError) Unwrap() error {
	return apperrors.ErrExtensionNotAccepted
}

func (e *StrandedError) Detail() map[string]any {
	return map[string]any{"namespaces": e.extensions, "problems": e.problems}
}
