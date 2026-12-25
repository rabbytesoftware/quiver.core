package settle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Drops interface {
	Arm()
	Restore(
		ctx context.Context,
		replaced domain.Arrow,
		needed []domain.Namespace,
	) error
}
