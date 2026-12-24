package jobrunner

import (
	"context"
	"log/slog"
	"maps"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner/internal/gate"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type sizer struct {
	crew       *crew
	ledger     *ledger
	queue      Queue
	runtime    Runtime
	performers map[downloadjob.Verb]Performer
	holding    Holding
	carrier    *carrier
	gate       *gate.Gate

	mu     sync.Mutex
	asking map[string]*task
	sized  map[string]sizes
}

func newSizer(
	crew *crew,
	ledger *ledger,
	queue Queue,
	runtime Runtime,
	performers map[downloadjob.Verb]Performer,
	holding Holding,
	carrier *carrier,
	entrance *gate.Gate,
) *sizer {
	return &sizer{
		crew:       crew,
		ledger:     ledger,
		queue:      queue,
		runtime:    runtime,
		performers: performers,
		holding:    holding,
		carrier:    carrier,
		gate:       entrance,
		asking:     map[string]*task{},
		sized:      map[string]sizes{},
	}
}

func (s *sizer) start(
	ctx context.Context,
	queue downloadjob.Queue,
) {
	for _, jobID := range s.gate.Returning(ctx, queue) {
		s.gate.TakeBack(jobID)
		s.askAgain(jobID)
	}
	for _, job := range queue.Waiting() {
		isBehind := queue.IsBehindAnother(job) || s.carrier.isAtWorkOn(job.Namespace)
		if isBehind || !s.needsSizes(job) {
			continue
		}
		s.ask(ctx, job)
	}
}

func (s *sizer) needsSizes(
	job downloadjob.Job,
) bool {
	if s.ledger.holds(job.ID) || s.carrier.carries(job.ID) {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, sized := s.sized[job.ID]
	return !sized && s.asking[job.ID] == nil
}

func (s *sizer) ask(
	ctx context.Context,
	job downloadjob.Job,
) {
	asking, question := newTask(ctx, job)
	s.mu.Lock()
	s.asking[job.ID] = question
	s.mu.Unlock()
	if !s.crew.spawn(ctx, func() { s.size(ctx, asking, job) }) {
		s.ended(job.ID)
	}
}

func (s *sizer) size(
	ctx context.Context,
	asking context.Context,
	job downloadjob.Job,
) {
	defer s.ended(job.ID)
	found, orders, err := s.sizesOf(asking, job)
	if asking.Err() != nil {
		return
	}
	s.remember(job.ID, found)
	if err != nil {
		slog.WarnContext(ctx, "job runner: ask how big a job is", "job", job.ID, "ns", job.Namespace, "err", err)
		s.gate.LineUp(job.ID)
		return
	}
	progress := found.progress()
	if progress.Files == 0 {
		s.proceed(ctx, asking, job, orders)
		return
	}
	s.gate.LineUp(job.ID)
	s.queue.Report(context.WithoutCancel(ctx), job.ID, progress)
}

func (s *sizer) proceed(
	ctx context.Context,
	asking context.Context,
	job downloadjob.Job,
	orders []domainRuntime.RunOrder,
) {
	if s.carrier.proceed(ctx, asking, job, orders) {
		s.askAgain(job.ID)
	}
}

func (s *sizer) sizesOf(
	ctx context.Context,
	job downloadjob.Job,
) (found sizes, orders []domainRuntime.RunOrder, err error) {
	err = s.holding.Claim(job)
	if err != nil {
		return nil, nil, err
	}
	orders, err = s.performers[job.Verb].Orders(ctx, job)
	if err != nil {
		return nil, nil, err
	}
	found = make(sizes, len(orders))
	for _, order := range s.carrier.withoutThoseOfOthers(orders) {
		found[order.Namespace], err = s.runtime.FetchSize(ctx, order)
		if err != nil {
			return nil, nil, err
		}
	}
	return found, orders, nil
}

func (s *sizer) remember(
	jobID string,
	found sizes,
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sized[jobID] = found
}

func (s *sizer) ended(
	jobID string,
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asking[jobID].stop(nil)
	delete(s.asking, jobID)
}

func (s *sizer) known(
	jobID string,
) (found sizes, ready bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found, sized := s.sized[jobID]
	return found, sized && s.asking[jobID] == nil
}

func (s *sizer) askAgain(
	jobID string,
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sized, jobID)
}

func (s *sizer) forget(
	isGone func(jobID string) bool,
) {
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.DeleteFunc(s.sized, func(jobID string, _ sizes) bool { return isGone(jobID) })
	for jobID, question := range s.asking {
		if !isGone(jobID) {
			continue
		}
		question.stop(nil)
	}
}
