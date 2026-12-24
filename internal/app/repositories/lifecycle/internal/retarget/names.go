package retarget

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Names interface {
	Take(
		ctx context.Context,
		names ...domain.Namespace,
	) (letGo func(), err error)
}
