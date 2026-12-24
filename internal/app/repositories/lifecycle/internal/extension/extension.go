package extension

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Extension interface {
	RemoveWithParent(
		ctx context.Context,
		parent domain.Namespace,
		mayGo func(ctx context.Context) error,
		leave func(ctx context.Context) error,
	) error
	Drain(
		ctx context.Context,
	) error
}

type extension struct {
	*removal
}

func New(
	runtime Runtime,
	graph Graph,
	withdraw func(ctx context.Context, ns domain.Namespace) error,
) Extension {
	return &extension{removal: newRemoval(runtime, graph, withdraw)}
}
