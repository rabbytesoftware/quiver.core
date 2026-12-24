package download

import "github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"

type QueueDTO struct {
	Paused bool     `json:"paused" yaml:"paused"`
	Jobs   []JobDTO `json:"jobs" yaml:"jobs"`
}

func QueueDTOFrom(
	queue downloadjob.Queue,
) QueueDTO {
	jobs := make([]JobDTO, 0, len(queue.Jobs))
	waiting := 0
	for _, job := range queue.Jobs {
		if !job.Stage.Waiting() {
			jobs = append(jobs, JobDTOFrom(job, nil))
			continue
		}
		jobs = append(jobs, JobDTOFrom(job, new(waiting)))
		waiting++
	}
	return QueueDTO{Paused: queue.Paused, Jobs: jobs}
}
