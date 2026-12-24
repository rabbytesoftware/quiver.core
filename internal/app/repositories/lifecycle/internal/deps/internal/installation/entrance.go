package installation

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Entrance interface {
	RefuseHeld(
		ctx context.Context,
		op string,
		names []domain.Namespace,
	) error
}
