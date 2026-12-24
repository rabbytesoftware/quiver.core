package commands

import (
	"time"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/commands/internal/rule"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Finish struct {
	ID       string
	Ending   downloadjob.Ending
	Progress downloadjob.Progress
	At       time.Time
	History  int
}

func (c Finish) AggregateID() string {
	return LocalQueue
}

func (c Finish) EventName() string {
	return "download.finished." + LocalQueue
}

func (c Finish) ShouldSnapshot() bool {
	return true
}

func (c Finish) Validate(
	current *downloadjob.Queue,
) error {
	job, found := queueOf(current).Find(c.ID)
	if !found {
		return rule.Refused(apperrors.ErrDownloadNotFound)
	}
	if job.Stage.Finished() {
		return rule.Refused(apperrors.ErrDownloadFinished)
	}
	return nil
}

func (c Finish) EmitEvent(
	current *downloadjob.Queue,
) downloadjob.Queue {
	queue := queueOf(current)
	job, _ := queue.Find(c.ID)
	job.FinishedAt = c.At
	job.Ending = &c.Ending
	return ended(current, job.Measured(c.Progress), c.History)
}
