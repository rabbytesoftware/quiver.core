package parentturn

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Links interface {
	ParentOf(
		ctx context.Context,
		extension domain.Namespace,
	) (parent domain.Namespace, linked bool, err error)
}
