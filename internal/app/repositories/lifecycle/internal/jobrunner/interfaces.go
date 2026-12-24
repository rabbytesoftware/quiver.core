package jobrunner

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Queue interface {
	Queue(
		ctx context.Context,
	) (downloadjob.Queue, error)
	Advance(
		ctx context.Context,
		id string,
		stage downloadjob.Stage,
	) error
	Replan(
		ctx context.Context,
		id string,
		target domain.Available,
		retired []domain.Namespace,
	) error
	Finish(
		ctx context.Context,
		id string,
		ending downloadjob.Ending,
	) error
	Report(
		ctx context.Context,
		id string,
		progress downloadjob.Progress,
	)
}

type Runtime interface {
	Fetch(
		ctx context.Context,
		order domainRuntime.RunOrder,
		report func(progress downloadjob.Progress),
	) error
	FetchSize(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) (downloadjob.Size, error)
	GetRuntime(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
}

type Performer interface {
	Orders(
		ctx context.Context,
		job downloadjob.Job,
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
}

type Holding interface {
	Sweep(
		queue downloadjob.Queue,
	) error
}
