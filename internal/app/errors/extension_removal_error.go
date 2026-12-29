package errors

import (
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type ExtensionRemovalError struct {
	refused domain.Namespace
	removed []domain.Namespace
	cause   error
}

func NewExtensionRemoval(
	refused domain.Namespace,
	removed []domain.Namespace,
	cause error,
) *ExtensionRemovalError {
	return &ExtensionRemovalError{refused: refused, removed: removed, cause: cause}
}

func (e *ExtensionRemovalError) Error() string {
	return fmt.Sprintf("%s: %s: %s", ErrExtensionRemovalFailed, e.refused, e.cause)
}

func (e *ExtensionRemovalError) Unwrap() []error {
	return []error{ErrExtensionRemovalFailed, e.cause}
}

func (e *ExtensionRemovalError) Detail() map[string]any {
	removed := make([]string, len(e.removed))
	for i, extension := range e.removed {
		removed[i] = extension.String()
	}
	_, sentence, _ := Describe(e.cause)
	return map[string]any{"namespaces": []string{e.refused.String()}, "removed": removed, "message": sentence}
}
