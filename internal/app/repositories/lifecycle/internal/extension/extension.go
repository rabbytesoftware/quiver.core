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
	MarkParent(
		ctx context.Context,
		extension domain.Namespace,
	) error
	NeedsParent(
		ctx context.Context,
		parent domain.Namespace,
	) (bool, error)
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
	*keeping
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	withdraw func(ctx context.Context, ns domain.Namespace) error,
	hasJob HasJobFn,
	platform domain.OS,
) Extension {
	return &extension{
		admission: &admission{arrow: arrow, runtime: runtime, graph: graph, platform: platform},
		removal:   newRemoval(runtime, graph, withdraw),
		keeping:   &keeping{arrow: arrow, runtime: runtime, graph: graph, hasJob: hasJob},
	}
}
