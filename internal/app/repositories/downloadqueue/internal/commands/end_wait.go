package commands

import "github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"

type EndWait struct {
	ID string
}

func (c EndWait) AggregateID() string {
	return LocalQueue
}

func (c EndWait) EventName() string {
	return "download.continued." + LocalQueue
}

func (c EndWait) ShouldSnapshot() bool {
	return true
}

func (c EndWait) Validate(
	current *downloadjob.Queue,
) error {
	return requireInstalling(current, c.ID)
}

func (c EndWait) EmitEvent(
	current *downloadjob.Queue,
) downloadjob.Queue {
	queue := queueOf(current)
	job, _ := queue.Find(c.ID)
	job.WaitingFor = ""
	return withJob(queue, job)
}
