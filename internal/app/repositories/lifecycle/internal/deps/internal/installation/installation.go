package installation

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Installation interface {
	MarkWanted(
		ctx context.Context,
		ns domain.Namespace,
	) error
	PlanInstall(
		ctx context.Context,
		ns domain.Namespace,
		vars map[string]string,
	) (target domain.Available, needed bool, err error)
	Orders(
		ctx context.Context,
		job downloadjob.Job,
	) ([]domainRuntime.RunOrder, error)
	OrdersOf(
		ctx context.Context,
		job downloadjob.Job,
		declared []domain.Namespace,
	) ([]domainRuntime.RunOrder, error)
	Judge(
		ctx context.Context,
		job downloadjob.Job,
	) (target domain.Available, moved bool, err error)
	Refresh(
		ctx context.Context,
		job downloadjob.Job,
	) error
	CarryOut(
		ctx context.Context,
		job downloadjob.Job,
	) error
	InstallAdded(
		ctx context.Context,
		job downloadjob.Job,
		added []domain.Namespace,
	) error
	InstallSynced(
		ctx context.Context,
		job downloadjob.Job,
		added []domain.Namespace,
	) error
	RunAwaited(
		ctx context.Context,
		order domainRuntime.RunOrder,
		begin func(
			ctx context.Context,
			order domainRuntime.RunOrder,
		) error,
	) error
}

type installation struct {
	*planner
	*awaiter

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
			orders:   &orders{arrow: arrow, runtime: runtime, graph: graph},
			brackets: brackets,
		},
		awaiter: &awaiter{runtime: runtime},
		arrow:   arrow,
		runtime: runtime,
		graph:   graph,
	}
}
