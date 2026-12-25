package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/commands/internal/rule"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Pause struct {
	ID string
}

func (c Pause) AggregateID() string {
	return LocalQueue
}

func (c Pause) EventName() string {
	return "download.paused." + LocalQueue
}

func (c Pause) ShouldSnapshot() bool {
	return true
}

func (c Pause) Validate(
	current *downloadjob.Queue,
) error {
	return rule.RequireFront(queueOf(current), c.ID)
}

func (c Pause) EmitEvent(
	current *downloadjob.Queue,
) downloadjob.Queue {
	queue := queueOf(current)
	queue.Paused = true
	return queue
}
