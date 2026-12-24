package jobrunner

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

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
	ListenEnded(
		ctx context.Context,
		ns domain.Namespace,
	) (<-chan domainRuntime.ArrowRuntime, func(), error)
	GetRuntime(
		ctx context.Context,
		ns domain.Namespace,
	) (*domainRuntime.ArrowRuntime, error)
	JobRuns(
		ctx context.Context,
		jobID string,
	) ([]domain.Namespace, error)
}
