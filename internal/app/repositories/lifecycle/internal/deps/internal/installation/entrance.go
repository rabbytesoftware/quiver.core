package installation

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Entrance interface {
	EnterNames(
		op string,
		names ...domain.Namespace,
	) (leave func(), err error)
	RefuseHeld(
		ctx context.Context,
		op string,
		names []domain.Namespace,
	) error
}
