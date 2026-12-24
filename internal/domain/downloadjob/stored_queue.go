package downloadjob

import (
	"cmp"
	"slices"
)

type storedQueue struct {
	Paused bool           `json:"paused"`
	Line   []string       `json:"line"`
	Jobs   map[string]Job `json:"jobs"`
}

func storedQueueOf(
	queue Queue,
) storedQueue {
	stored := storedQueue{Paused: queue.Paused, Line: []string{}, Jobs: make(map[string]Job, len(queue.Jobs))}
	for _, job := range queue.Jobs {
		stored.Jobs[job.ID] = job
		if job.Stage.Finished() {
			continue
		}
		stored.Line = append(stored.Line, job.ID)
	}
	return stored
}

func (s storedQueue) queue() Queue {
	jobs := make([]Job, 0, len(s.Jobs))
	for _, id := range s.Line {
		job, known := s.Jobs[id]
		if !known {
			continue
		}
		jobs = append(jobs, job)
	}
	return Queue{Paused: s.Paused, Jobs: append(jobs, s.finished()...)}
}

func (s storedQueue) finished() []Job {
	jobs := make([]Job, 0, len(s.Jobs))
	for _, job := range s.Jobs {
		if !job.Stage.Finished() {
			continue
		}
		jobs = append(jobs, job)
	}
	slices.SortFunc(jobs, func(a, b Job) int {
		return cmp.Or(b.FinishedAt.Compare(a.FinishedAt), cmp.Compare(a.ID, b.ID))
	})
	return jobs
}
