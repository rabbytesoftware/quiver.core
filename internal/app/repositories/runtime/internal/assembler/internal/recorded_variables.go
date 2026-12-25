package assemblerinternal

import (
	"maps"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func RecordedVariables(
	arrow *domain.Arrow,
	steps []domainStep.Step,
	recorded map[string]string,
) (map[string]string, error) {
	if err := requireReferenced(arrow.Variables, steps, recorded); err != nil {
		return nil, err
	}
	return maps.Clone(recorded), nil
}
