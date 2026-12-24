package commands

import (
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type RecordSteps struct {
	ID string
}

func (c RecordSteps) AggregateID() string {
	return LocalQueue
}

func (c RecordSteps) EventName() string {
	return "download.stepped." + LocalQueue
}

func (c RecordSteps) ShouldSnapshot() bool {
	return true
}

func (c RecordSteps) Validate(
	current *downloadjob.Queue,
) error {
	job, found := queueOf(current).Find(c.ID)
	if !found {
		return refused(apperrors.ErrDownloadNotFound)
	}
	if job.Stage != downloadjob.StageInstalling {
		return refused(apperrors.ErrStateViolation)
	}
	return nil
}

func (c RecordSteps) EmitEvent(
	current *downloadjob.Queue,
) downloadjob.Queue {
	queue := queueOf(current)
	job, _ := queue.Find(c.ID)
	job.Stepped = true
	return withJob(queue, job)
}
