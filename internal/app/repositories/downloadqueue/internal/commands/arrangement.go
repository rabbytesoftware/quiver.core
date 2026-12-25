package commands

import (
	"cmp"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func withJob(
	queue downloadjob.Queue,
	job downloadjob.Job,
) downloadjob.Queue {
	at := slices.IndexFunc(queue.Jobs, func(other downloadjob.Job) bool { return other.ID == job.ID })
	queue.Jobs[at] = job
	return arranged(queue)
}

func placed(
	queue downloadjob.Queue,
	job downloadjob.Job,
	position int,
) downloadjob.Queue {
	queue.Jobs = slices.DeleteFunc(queue.Jobs, func(other downloadjob.Job) bool { return other.ID == job.ID })
	installing := len(queue.Jobs) - len(queue.Waiting()) - len(queue.Finished())
	queue.Jobs = slices.Insert(queue.Jobs, installing+position, job)
	return queue
}

func ended(
	current *downloadjob.Queue,
	job downloadjob.Job,
	history int,
) downloadjob.Queue {
	queue := queueOf(current)
	job.Stage = job.Ending.Outcome
	job.Variables = nil
	job.WaitingFor = ""
	jobs := slices.DeleteFunc(queue.Jobs, func(other downloadjob.Job) bool { return other.ID == job.ID })
	queue.Jobs = append([]downloadjob.Job{job}, jobs...)
	queue = arranged(queue)
	kept := len(queue.Jobs) - max(len(queue.Finished())-history, 0)
	queue.Jobs = queue.Jobs[:kept]
	return queue
}

func arranged(
	queue downloadjob.Queue,
) downloadjob.Queue {
	slices.SortStableFunc(queue.Jobs, func(a, b downloadjob.Job) int {
		return cmp.Compare(groupOf(a.Stage), groupOf(b.Stage))
	})
	queue.Paused = queue.Paused && len(queue.Waiting()) > 0
	return queue
}

func groupOf(
	stage downloadjob.Stage,
) int {
	switch {
	case stage.Finished():
		return 2
	case stage.Waiting():
		return 1
	}
	return 0
}
