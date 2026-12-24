package installation

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/awaiting"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/order"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Installation interface {
	Planning
	Performing
	Adding

	InstallSynced(
		ctx context.Context,
		job downloadjob.Job,
		added []domain.Namespace,
	) error
	Refresh(
		ctx context.Context,
		job downloadjob.Job,
	) error
}

type installation struct {
	*planner
	awaiting.Awaiter

	arrow   Arrow
	runtime Runtime
	graph   Graph
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	brackets Brackets,
) Installation {
	return &installation{
		planner: &planner{
			Listing:  order.NewListing(arrow, runtime, graph),
			arrow:    arrow,
			runtime:  runtime,
			graph:    graph,
			brackets: brackets,
		},
		Awaiter: awaiting.NewAwaiter(runtime),
		arrow:   arrow,
		runtime: runtime,
		graph:   graph,
	}
}
