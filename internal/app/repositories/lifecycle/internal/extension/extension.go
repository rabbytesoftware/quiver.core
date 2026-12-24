package extension

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Extension interface {
	JoinParent(
		ctx context.Context,
		ns domain.Namespace,
	) error
	JoinWithOlder(
		ctx context.Context,
		ns domain.Namespace,
		refusal error,
	) error
	RequireNoneStranded(
		ctx context.Context,
		parent domain.Namespace,
		target *domain.Arrow,
	) error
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
	*admission
	*removal
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	withdraw func(ctx context.Context, ns domain.Namespace) error,
	platform domain.OS,
) Extension {
	return &extension{
		admission: &admission{arrow: arrow, runtime: runtime, graph: graph, platform: platform},
		removal:   newRemoval(runtime, graph, withdraw),
	}
}
