package rowremoval

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Links interface {
	ExtensionsOf(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Namespace, error)
	UnlinkExtension(
		ctx context.Context,
		extension domain.Namespace,
	) error
}
