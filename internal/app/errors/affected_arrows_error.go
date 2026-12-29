package errors

import (
	"fmt"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type AffectedArrowsError struct {
	reason     error
	namespaces []string
}

func NewAffectedArrows(
	reason error,
	arrows []domain.Namespace,
) *AffectedArrowsError {
	namespaces := make([]string, 0, len(arrows))
	for _, arrow := range arrows {
		namespaces = append(namespaces, arrow.String())
	}
	return &AffectedArrowsError{reason: reason, namespaces: namespaces}
}

func (e *AffectedArrowsError) Error() string {
	return fmt.Sprintf("%s: %s", e.reason, strings.Join(e.namespaces, ", "))
}

func (e *AffectedArrowsError) Unwrap() error {
	return e.reason
}

func (e *AffectedArrowsError) Detail() map[string]any {
	return map[string]any{"namespaces": e.namespaces}
}
