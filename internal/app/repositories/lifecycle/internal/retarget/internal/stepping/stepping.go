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
	look Look

	mu   sync.Mutex
	jobs map[string]running
}

func New(
	look Look,
) Stepping {
	return &stepping{look: look, jobs: map[string]running{}}
}

func (s *stepping) Enter(
	job downloadjob.Job,
	stop context.CancelCauseFunc,
) (leave func()) {
	s.register(running{job: job, stop: stop})
	letLook := s.look.HoldLook()
	return func() { s.leave(job.ID, letLook) }
}

func (s *stepping) register(
	begun running,
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[begun.job.ID] = begun
}

func (s *stepping) leave(
	jobID string,
	letLook func(),
) {
	defer letLook()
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
