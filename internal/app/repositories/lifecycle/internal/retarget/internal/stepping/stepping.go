package stepping

import (
	"context"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Stepping interface {
	Enter(
		job downloadjob.Job,
		stop context.CancelCauseFunc,
	) (leave func())
	Cancel(
		jobID string,
	) (isCancelled bool)
	Of(
		ns domain.Namespace,
	) (job downloadjob.Job, isRunning bool)
}

type stepping struct {
	mu   sync.Mutex
	jobs map[string]running
}

func New() Stepping {
	return &stepping{jobs: map[string]running{}}
}

func (s *stepping) Enter(
	job downloadjob.Job,
	stop context.CancelCauseFunc,
) (leave func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[job.ID] = running{job: job, stop: stop}
	return func() { s.leave(job.ID) }
}

func (s *stepping) leave(
	jobID string,
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.jobs, jobID)
}

func (s *stepping) Cancel(
	jobID string,
) (isCancelled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found, isRunning := s.jobs[jobID]
	if isRunning {
		found.stop(downloadjob.ErrCancelled)
	}
	return isRunning
}

func (s *stepping) Of(
	ns domain.Namespace,
) (job downloadjob.Job, isRunning bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, found := range s.jobs {
		if found.job.Namespace == ns {
			return found.job, true
		}
	}
	return downloadjob.Job{}, false
}
