package removal

import (
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type RemovalError struct {
	refused domain.Namespace
	removed []domain.Namespace
	cause   error
}

func (e *RemovalError) Error() string {
	return fmt.Sprintf("%s: %s: %s", apperrors.ErrExtensionRemovalFailed, e.refused, e.cause)
}

func (e *RemovalError) Unwrap() []error {
	return []error{apperrors.ErrExtensionRemovalFailed, e.cause}
}

func (e *RemovalError) Detail() map[string]any {
	removed := make([]string, len(e.removed))
	for i, extension := range e.removed {
		removed[i] = extension.String()
	}
	return map[string]any{
		"namespaces": []string{e.refused.String()},
		"removed":    removed,
		"message":    e.message(),
	}
}

func (e *RemovalError) message() string {
	if failed, ok := errors.AsType[*stepError](e.cause); ok {
		return failed.reason
	}
	_, sentence, _ := apperrors.Describe(e.cause)
	return sentence
}
