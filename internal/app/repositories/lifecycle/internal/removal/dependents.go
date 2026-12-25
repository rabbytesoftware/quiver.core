package removal

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Dependents interface {
	Dependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
}
