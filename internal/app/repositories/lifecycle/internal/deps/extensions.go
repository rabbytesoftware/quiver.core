package deps

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Extensions interface {
	RemoveWithParent(
		ctx context.Context,
		parent domain.Namespace,
		mayGo func(ctx context.Context) error,
		leave func(ctx context.Context) error,
	) error
}
