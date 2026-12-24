package cleanup

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func dependenciesOf(
	arrow models.ArrowView,
) (found []domain.Namespace) {
	for _, version := range arrow.Versions {
		if version.Metadata.UserInstalled {
			continue
		}
		found = append(found, version.Namespace)
	}
	return found
}
