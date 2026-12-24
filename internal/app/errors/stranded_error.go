package errors

import (
	"fmt"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
)

type StrandedError struct {
	extensions []string
	problems   []extensionfit.Problem
}

func (e *StrandedError) With(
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

func (e *StrandedError) OrNil() error {
	if len(e.extensions) == 0 {
		return nil
	}
	return e
}

func (e *StrandedError) Error() string {
	return fmt.Sprintf("%s: %s", ErrExtensionNotAccepted, strings.Join(e.extensions, ", "))
}

func (e *StrandedError) Unwrap() error {
	return ErrExtensionNotAccepted
}

func (e *StrandedError) Detail() map[string]any {
	return map[string]any{"namespaces": e.extensions, "problems": e.problems}
}
