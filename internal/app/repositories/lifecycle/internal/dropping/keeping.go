package dropping

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Keeping interface {
	IsNeeded(
		ctx context.Context,
		arrow domain.Arrow,
		leaving domain.Namespace,
	) (bool, error)
}
