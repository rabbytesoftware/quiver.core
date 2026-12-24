package jobrunner

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"sync"
	"time"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const stopShare = 2

type JobRunner interface {
	Start(
		ctx context.Context,
	) error
	Stop(
		ctx context.Context,
	) error
	Wake()
	Abandon(
		ns domain.Namespace,
	)
	Concluded(
		ctx context.Context,
		jobID string,
	) error
}

type jobRunner struct {
	queue      Queue
	runtime    Runtime
	performers map[downloadjob.Verb]Performer
	holding    Holding
	signal     chan struct{}

	mu        sync.Mutex
	halt      context.CancelFunc
	halted    chan struct{}
	fetching  *task
	sizing    *task
	sized     map[string]sizes
	refreshed map[string]bool
	replanned map[string]bool
	carried   map[string]*carriage
	children  sync.WaitGroup
}

func New(
	queue Queue,
	runtime Runtime,
	performers map[downloadjob.Verb]Performer,
	holding Holding,
) JobRunner {
	return &jobRunner{
		queue:      queue,
		runtime:    runtime,
		performers: performers,
		holding:    holding,
		signal:     make(chan struct{}, 1),
		sized:      map[string]sizes{},
		refreshed:  map[string]bool{},
		replanned:  map[string]bool{},
		carried:    map[string]*carriage{},
	}
}

func (r *jobRunner) Start(
	ctx context.Context,
) error {
	if err := r.recover(ctx); err != nil {
		return fmt.Errorf("job runner: %w", err)
	}
	running, halt := context.WithCancel(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.halt = halt
	r.halted = make(chan struct{})
	go r.run(running, r.halted)
	return nil
}

func (r *jobRunner) Stop(
	ctx context.Context,
) error {
	r.mu.Lock()
	halt, halted := r.halt, r.halted
	r.mu.Unlock()
	if halt == nil {
		return nil
	}
	halt()
	waiting, cancel := partOf(ctx)
	defer cancel()
	select {
	case <-halted:
		return nil
	case <-waiting.Done():
		return fmt.Errorf("job runner: stop: %w", waiting.Err())
	}
}

func partOf(
	ctx context.Context,
) (context.Context, context.CancelFunc) {
	deadline, bounded := ctx.Deadline()
	if !bounded {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, time.Until(deadline)/stopShare)
}

func (r *jobRunner) Wake() {
	select {
	case r.signal <- struct{}{}:
	default:
	}
}

func (r *jobRunner) run(
	ctx context.Context,
	halted chan<- struct{},
) {
	defer close(halted)
	defer r.children.Wait()
	for ctx.Err() == nil {
		r.step(ctx)
		select {
		case <-r.signal:
		case <-ctx.Done():
		}
	}
}

func (r *jobRunner) step(
	ctx context.Context,
) {
	queue, err := r.queue.Queue(context.WithoutCancel(ctx))
	if err != nil {
		slog.ErrorContext(ctx, "job runner: read the queue", "err", err)
		return
	}
	r.forgetFinished(queue)
	if r.stopReplaced(queue) {
		return
	}
	if err := r.holding.Sweep(queue); err != nil {
		slog.WarnContext(ctx, "job runner: delete the folders no job needs", "err", err)
	}
	if err := r.requeueReplaced(ctx, queue); err != nil {
		slog.ErrorContext(ctx, "job runner: put a replaced download back", "err", err)
		return
	}
	r.sizeNext(ctx, queue)
	r.fetchFront(ctx, queue)
}

func (r *jobRunner) forgetFinished(
	queue downloadjob.Queue,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	unknown := func(id string) bool {
		job, found := queue.Find(id)
		return !found || job.Stage.Finished()
	}
	maps.DeleteFunc(r.sized, func(id string, _ sizes) bool { return unknown(id) })
	maps.DeleteFunc(r.refreshed, func(id string, _ bool) bool { return unknown(id) })
	maps.DeleteFunc(r.replanned, func(id string, _ bool) bool { return unknown(id) })
}

func (r *jobRunner) spawn(
	run func(),
) {
	r.children.Go(func() {
		defer r.Wake()
		run()
	})
}

func (r *jobRunner) fail(
	ctx context.Context,
	job downloadjob.Job,
	reason error,
) {
	code, sentence, detail := apperrors.Describe(reason)
	slog.WarnContext(ctx, "job runner: a job failed", "job", job.ID, "ns", job.Namespace, "code", code, "err", reason)
	r.finish(ctx, job, downloadjob.Ending{
		Outcome: downloadjob.StageFailed, Code: code, Message: sentence, Detail: detail,
	})
}

func (r *jobRunner) finish(
	ctx context.Context,
	job downloadjob.Job,
	ending downloadjob.Ending,
) {
	if err := r.queue.Finish(context.WithoutCancel(ctx), job.ID, ending); err != nil {
		slog.WarnContext(ctx, "job runner: record how a job ended", "job", job.ID, "outcome", ending.Outcome, "err", err)
	}
}
