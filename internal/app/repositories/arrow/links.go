package arrow

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Links interface {
	ParentOf(
		ctx context.Context,
		extension domain.Namespace,
	) (parent domain.Namespace, linked bool, err error)
	ExtensionsOf(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Namespace, error)
}

func WithLinks(
	links Links,
) Option {
	return func(o *options) { o.links = links }
}
