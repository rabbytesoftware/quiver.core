package errors

import (
	"fmt"
	"maps"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type AffectedArrowsError struct {
	reason     error
	namespaces []string
	more       map[string]any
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
	detail := map[string]any{"namespaces": e.namespaces}
	maps.Copy(detail, e.more)
	return detail
}

func (e *AffectedArrowsError) With(
	key string,
	value any,
) *AffectedArrowsError {
	more := maps.Clone(e.more)
	if more == nil {
		more = make(map[string]any)
	}
	more[key] = value
	return &AffectedArrowsError{reason: e.reason, namespaces: e.namespaces, more: more}
}
