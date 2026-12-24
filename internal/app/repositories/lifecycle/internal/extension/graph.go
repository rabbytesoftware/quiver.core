package extension

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Graph interface {
	LinkExtension(
		ctx context.Context,
		extension domain.Namespace,
		parent domain.Namespace,
	) error
	UnlinkExtension(
		ctx context.Context,
		extension domain.Namespace,
	) error
	ExtensionsOf(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Namespace, error)
}
