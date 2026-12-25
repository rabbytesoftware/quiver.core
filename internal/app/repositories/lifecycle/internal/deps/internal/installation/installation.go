package installation

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/awaiting"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/order"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/installation/internal/placing"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Installation interface {
	Planning
	order.Ordering
	Adding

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

	graph    Graph
	dropping Dropping
}

func New(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	open func(
		ctx context.Context,
		ns domain.Namespace,
	) (done func(), err error),
	entrance Entrance,
	family placing.Family,
	dropping Dropping,
) Installation {
	listing := order.NewListing(arrow, runtime, graph)
	return &installation{
		planner: &planner{
			Listing:  listing,
			arrow:    arrow,
			runtime:  runtime,
			open:     open,
			entrance: entrance,
			places:   placing.New(family, open, arrow, runtime, listing, graph),
		},
		Awaiter:  awaiting.NewAwaiter(runtime),
		graph:    graph,
		dropping: dropping,
	}
}
