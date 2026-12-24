package commands

import (
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Enqueue struct {
	Job downloadjob.Job
}

func (c Enqueue) AggregateID() string {
	return LocalQueue
}

func (c Enqueue) EventName() string {
	return "download.enqueued." + LocalQueue
}

func (c Enqueue) ShouldSnapshot() bool {
	return true
}

func (c Enqueue) Validate(
	current *downloadjob.Queue,
) error {
	if slices.ContainsFunc(queueOf(current).Open(c.Job.Namespace), c.isInItsPlace) {
		return refused(apperrors.ErrAlreadyExists)
	}
	return nil
}

func (c Enqueue) EmitEvent(
	current *downloadjob.Queue,
) downloadjob.Queue {
	queue := queueOf(current)
	job := c.Job
	job.Stage = downloadjob.StageQueued
	queue.Jobs = append(queue.Jobs, job)
	return arranged(queue)
}

func (c Enqueue) isInItsPlace(
	open downloadjob.Job,
) bool {
	return open.Verb == c.Job.Verb || open.Stage.Waiting()
}
