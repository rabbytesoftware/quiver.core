package commands

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Cancel struct {
	ID       string
	Progress downloadjob.Progress
	At       time.Time
	History  int
}

func (c Cancel) AggregateID() string {
	return LocalQueue
}

func (c Cancel) EventName() string {
	return "download.cancelled." + LocalQueue
}

func (c Cancel) ShouldSnapshot() bool {
	return true
}

func (c Cancel) Validate(
	current *downloadjob.Queue,
) error {
	return requireWaiting(current, c.ID)
}

func (c Cancel) EmitEvent(
	current *downloadjob.Queue,
) downloadjob.Queue {
	queue := queueOf(current)
	job, _ := queue.Find(c.ID)
	job.FinishedAt = c.At
	job.Ending = &downloadjob.Ending{Outcome: downloadjob.StageCancelled}
	return ended(current, measured(job, c.Progress), c.History)
}
