package commands

import "github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"

type Resume struct {
	ID string
}

func (c Resume) AggregateID() string {
	return LocalQueue
}

func (c Resume) EventName() string {
	return "download.resumed." + LocalQueue
}

func (c Resume) ShouldSnapshot() bool {
	return true
}

func (c Resume) Validate(
	current *downloadjob.Queue,
) error {
	return requireFrontOrDownloading(current, c.ID)
}

func (c Resume) EmitEvent(
	current *downloadjob.Queue,
) downloadjob.Queue {
	queue := queueOf(current)
	queue.Paused = false
	return queue
}
