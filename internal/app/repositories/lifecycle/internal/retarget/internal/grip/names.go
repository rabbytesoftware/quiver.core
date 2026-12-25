package grip

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Names interface {
	Take(
		ctx context.Context,
		names ...domain.Namespace,
	) (letGo func(), err error)
	Lend(
		ns domain.Namespace,
		beside domain.Namespace,
	)
	Reclaim(
		ctx context.Context,
		names ...domain.Namespace,
	) error
}
