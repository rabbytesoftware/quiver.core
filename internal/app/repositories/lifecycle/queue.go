package lifecycle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Queue interface {
	jobrunner.Queue
	Enqueue(
		ctx context.Context,
		job downloadjob.Job,
	) error
	Cancel(
		ctx context.Context,
		id string,
	) error
	Find(
		ctx context.Context,
		ns domain.Namespace,
	) (downloadjob.Job, bool, error)
	RecordFailure(
		ctx context.Context,
		id string,
		reason error,
	) error
	OnChanged(
		react func(ctx context.Context, queue downloadjob.Queue),
	) error
}
