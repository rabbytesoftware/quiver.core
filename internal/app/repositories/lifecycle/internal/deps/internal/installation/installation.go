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
	order.Ordering
	Adding
	Needing

	Judge(
		ctx context.Context,
		job downloadjob.Job,
	) (target domain.Available, moved bool, err error)
	CarryOut(
		ctx context.Context,
		job downloadjob.Job,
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
	gate    Entrance
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	brackets Brackets,
	entrance Entrance,
) Installation {
	return &installation{
		planner: &planner{
			Listing:  order.NewListing(arrow, runtime, graph),
			arrow:    arrow,
			runtime:  runtime,
			graph:    graph,
			brackets: brackets,
			entrance: entrance,
		},
		Awaiter: awaiting.NewAwaiter(runtime),
		arrow:   arrow,
		runtime: runtime,
		graph:   graph,
		gate:    entrance,
	}
}
