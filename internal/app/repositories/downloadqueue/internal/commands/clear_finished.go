package commands

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type ClearFinished struct{}

func (c ClearFinished) AggregateID() string {
	return LocalQueue
}

func (c ClearFinished) EventName() string {
	return "download.cleared." + LocalQueue
}

func (c ClearFinished) ShouldSnapshot() bool {
	return true
}

func (c ClearFinished) Validate(
	_ *downloadjob.Queue,
) error {
	return nil
}

func (c ClearFinished) EmitEvent(
	current *downloadjob.Queue,
) downloadjob.Queue {
	queue := queueOf(current)
	queue.Jobs = slices.DeleteFunc(queue.Jobs, func(job downloadjob.Job) bool { return job.Stage.Finished() })
	return queue
}
