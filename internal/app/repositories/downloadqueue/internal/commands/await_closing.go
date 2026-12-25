package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/commands/internal/rule"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type AwaitClosing struct {
	ID  string
	App domain.Namespace
}

func (c AwaitClosing) AggregateID() string {
	return LocalQueue
}

func (c AwaitClosing) EventName() string {
	return "download.waiting." + LocalQueue
}

func (c AwaitClosing) ShouldSnapshot() bool {
	return true
}

func (c AwaitClosing) Validate(
	current *downloadjob.Queue,
) error {
	return rule.RequireInstalling(queueOf(current), c.ID)
}

func (c AwaitClosing) EmitEvent(
	current *downloadjob.Queue,
) downloadjob.Queue {
	queue := queueOf(current)
	job, _ := queue.Find(c.ID)
	job.WaitingFor = c.App
	return withJob(queue, job)
}
