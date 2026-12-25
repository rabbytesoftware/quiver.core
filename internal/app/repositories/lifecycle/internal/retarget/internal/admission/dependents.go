package admission

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Dependents interface {
	VersionDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
}
