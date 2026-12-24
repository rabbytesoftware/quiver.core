package settle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type TargetDeps interface {
	Retire(
		ctx context.Context,
		names []domain.Namespace,
	) ([]domain.Namespace, error)
}
