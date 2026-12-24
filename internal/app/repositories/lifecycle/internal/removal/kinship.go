package removal

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Kinship interface {
	ExtensionsOf(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Namespace, error)
	GetDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
}
