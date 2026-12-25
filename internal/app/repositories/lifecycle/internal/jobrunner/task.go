package jobrunner

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type task struct {
	jobID     string
	namespace domain.Namespace
	stop      context.CancelCauseFunc
	over      <-chan struct{}
	installs  []domain.Namespace
	mayCancel bool
}

func newTask(
	ctx context.Context,
	job downloadjob.Job,
) (context.Context, *task) {
	doing, stop := context.WithCancelCause(ctx)
	return doing, &task{jobID: job.ID, namespace: job.Namespace, stop: stop, over: doing.Done(), mayCancel: job.SwitchTo != ""}
}
