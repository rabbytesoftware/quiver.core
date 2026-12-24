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
}

func newTask(
	ctx context.Context,
	job downloadjob.Job,
) (context.Context, *task) {
	doing, stop := context.WithCancelCause(ctx)
	return doing, &task{jobID: job.ID, namespace: job.Namespace, stop: stop}
}

func (t *task) isFor(
	jobID string,
) bool {
	return t != nil && t.jobID == jobID
}
