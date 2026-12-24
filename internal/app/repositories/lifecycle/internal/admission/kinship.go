package admission

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Kinship interface {
	ExtensionsOf(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Namespace, error)
}
