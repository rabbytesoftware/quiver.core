package deps

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Keeping interface {
	MarkParent(
		ctx context.Context,
		extension domain.Namespace,
	) error
	IsNeeded(
		ctx context.Context,
		arrow domain.Arrow,
		leaving domain.Namespace,
	) (bool, error)
}
