package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/commands/internal/rule"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type RecordFailure struct {
	ID     string
	Reason downloadjob.Ending
}

func (c RecordFailure) AggregateID() string {
	return LocalQueue
}

func (c RecordFailure) EventName() string {
	return "download.failing." + LocalQueue
}

func (c RecordFailure) ShouldSnapshot() bool {
	return true
}

func (c RecordFailure) Validate(
	current *downloadjob.Queue,
) error {
	return rule.RequireInstalling(queueOf(current), c.ID)
}

func (c RecordFailure) EmitEvent(
	current *downloadjob.Queue,
) downloadjob.Queue {
	queue := queueOf(current)
	job, _ := queue.Find(c.ID)
	job.Reason = &c.Reason
	return withJob(queue, job)
}
