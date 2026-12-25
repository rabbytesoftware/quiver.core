package commands

import (
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/commands/internal/rule"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Move struct {
	ID       string
	Position int
}

func (c Move) AggregateID() string {
	return LocalQueue
}

func (c Move) EventName() string {
	return "download.moved." + LocalQueue
}

func (c Move) ShouldSnapshot() bool {
	return true
}

func (c Move) Validate(
	current *downloadjob.Queue,
) error {
	return rule.RequireWaiting(queueOf(current), c.ID)
}

func (c Move) EmitEvent(
	current *downloadjob.Queue,
) downloadjob.Queue {
	queue := queueOf(current)
	moved, _ := queue.Find(c.ID)
	position := min(max(c.Position, 0), len(queue.Waiting())-1)
	queue = placed(queue, moved, position)
	queue.Paused = queue.Paused && position > 0
	return queue
}
