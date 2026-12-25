package settle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Drops interface {
	Arm()
	Restore(
		ctx context.Context,
		parent domain.Namespace,
		installed *domain.Arrow,
	) error
}
