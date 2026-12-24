package familylinks

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Kin interface {
	ParentOf(
		ctx context.Context,
		extension domain.Namespace,
	) (parent domain.Namespace, linked bool, err error)
	ExtensionsOf(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Namespace, error)
}
