package lifecycle

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Queue interface {
	jobrunner.Queue
	bracket.Failures
	retarget.Waits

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
	OnChanged(
		react func(ctx context.Context, queue downloadjob.Queue),
	) error
}
