package settle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type TargetDeps interface {
	Retire(
		ctx context.Context,
		owner domain.Namespace,
		names []domain.Namespace,
		kept []domain.Namespace,
	) ([]domain.Namespace, error)
}
