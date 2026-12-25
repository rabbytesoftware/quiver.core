package commands

import (
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/commands/internal/rule"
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
	if _, found := queueOf(current).Unfinished(c.Job.Namespace); found {
		return rule.Refused(apperrors.ErrAlreadyExists)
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
