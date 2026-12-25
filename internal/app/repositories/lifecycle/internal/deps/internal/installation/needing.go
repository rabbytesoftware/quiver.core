package installation

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Needing interface {
	Needs(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
}
