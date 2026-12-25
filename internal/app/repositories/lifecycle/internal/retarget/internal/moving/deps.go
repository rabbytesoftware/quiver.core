package moving

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Deps interface {
	Retire(
		ctx context.Context,
		owner domain.Namespace,
		names []domain.Namespace,
		kept []domain.Namespace,
	) ([]domain.Namespace, error)
}
