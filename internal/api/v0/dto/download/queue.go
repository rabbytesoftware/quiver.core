package download

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type QueueDTO struct {
	Paused bool     `json:"paused" yaml:"paused"`
	Jobs   []JobDTO `json:"jobs" yaml:"jobs"`
}

func QueueDTOFrom(
	queue downloadjob.Queue,
) QueueDTO {
	waiting := queue.Waiting()
	jobs := make([]JobDTO, 0, len(queue.Jobs))
	for _, job := range queue.Jobs {
		jobs = append(jobs, JobDTOFrom(job, positionIn(waiting, job)))
	}
	return QueueDTO{Paused: queue.Paused, Jobs: jobs}
}

func positionIn(
	waiting []downloadjob.Job,
	job downloadjob.Job,
) *int {
	at := slices.IndexFunc(waiting, func(other downloadjob.Job) bool { return other.ID == job.ID })
	if at < 0 {
		return nil
	}
	return &at
}
