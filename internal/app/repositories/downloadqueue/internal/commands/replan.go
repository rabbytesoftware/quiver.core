package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/commands/internal/rule"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Replan struct {
	ID      string
	Target  domain.Available
	Retired []domain.Namespace
}

func (c Replan) AggregateID() string {
	return LocalQueue
}

func (c Replan) EventName() string {
	return "download.replanned." + LocalQueue
}

func (c Replan) ShouldSnapshot() bool {
	return true
}

func (c Replan) Validate(
	current *downloadjob.Queue,
) error {
	return rule.RequireWaiting(queueOf(current), c.ID)
}

func (c Replan) EmitEvent(
	current *downloadjob.Queue,
) downloadjob.Queue {
	queue := queueOf(current)
	job, _ := queue.Find(c.ID)
	job.Target = c.Target
	job.Retired = c.Retired
	return withJob(queue, job)
}
