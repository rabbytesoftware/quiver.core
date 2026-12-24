package extension

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Graph interface {
	ExtensionsOf(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Namespace, error)
}
