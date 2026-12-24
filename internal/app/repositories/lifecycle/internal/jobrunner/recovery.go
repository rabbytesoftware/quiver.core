package jobrunner

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner/internal/conclusion"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type recovery struct {
	ledger     *ledger
	queue      Queue
	performers map[downloadjob.Verb]Performer
	conclusion conclusion.Conclusion
	done       bool

	mu        sync.Mutex
	listens   bool
	postponed []downloadjob.Job
}

func newRecovery(
	ledger *ledger,
	queue Queue,
	performers map[downloadjob.Verb]Performer,
	ending conclusion.Conclusion,
) *recovery {
	return &recovery{ledger: ledger, queue: queue, performers: performers, conclusion: ending}
}

func (r *recovery) recover(
	ctx context.Context,
	queue downloadjob.Queue,
) {
	r.done = true
	for _, job := range queue.Jobs {
		if job.Stage.Finished() {
			continue
		}
		r.recoverJob(ctx, job)
	}
}

func (r *recovery) recoverJob(
	ctx context.Context,
	job downloadjob.Job,
) {
	if r.performers[job.Verb] == nil || !job.Stage.Known() {
		r.ledger.fail(ctx, job, fmt.Errorf("a %q job at %q is not one this version knows", job.Verb, job.Stage))
		return
	}
	switch job.Stage {
	case downloadjob.StageDownloading:
		r.write(ctx, job, r.queueAgain)
	case downloadjob.StageInstalling:
		r.concludeOrPostpone(ctx, job)
	case downloadjob.StageQueued, downloadjob.StageDone, downloadjob.StageFailed, downloadjob.StageCancelled:
	}
}

func (r *recovery) write(
	ctx context.Context,
	job downloadjob.Job,
	entry func(
		ctx context.Context,
		job downloadjob.Job,
	) error,
) {
	r.ledger.write(ctx, job.ID, func(ctx context.Context) error { return entry(ctx, job) })
}

func (r *recovery) queueAgain(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return r.queue.Advance(context.WithoutCancel(ctx), job.ID, downloadjob.StageQueued)
}

func (r *recovery) concludeOrPostpone(
	ctx context.Context,
	job downloadjob.Job,
) {
	switcher, waits := r.performers[job.Verb].(Switcher)
	if !waits {
		r.write(ctx, job, r.conclude)
		return
	}
	if err := switcher.Hold(ctx, job); err != nil {
		slog.WarnContext(ctx, "job runner: hold the names of a job", "job", job.ID, "ns", job.Namespace, "err", err)
	}
	if r.postpone(job) {
		return
	}
	r.write(ctx, job, r.conclude)
}

func (r *recovery) postpone(
	job downloadjob.Job,
) (isPostponed bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.listens {
		return false
	}
	r.postponed = append(r.postponed, job)
	return true
}

func (r *recovery) goOn(
	ctx context.Context,
) {
	r.mu.Lock()
	r.listens = true
	postponed := r.postponed
	r.postponed = nil
	r.mu.Unlock()
	for _, job := range postponed {
		r.write(ctx, job, r.conclude)
	}
}

func (r *recovery) conclude(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return r.conclusion.Conclude(ctx, job, apperrors.ErrInterrupted)
}
