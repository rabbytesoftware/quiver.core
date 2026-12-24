package jobrunner

import (
	"context"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func (r *jobRunner) install(
	ctx context.Context,
	job downloadjob.Job,
) {
	carrying, cancel := context.WithCancelCause(ctx)
	r.mu.Lock()
	r.carried[job.ID] = &carriage{ns: job.Namespace, cancel: cancel, ended: make(chan struct{})}
	r.mu.Unlock()
	if err := r.queue.Advance(context.WithoutCancel(ctx), job.ID, downloadjob.StageInstalling); err != nil {
		slog.InfoContext(ctx, "job runner: a job was stopped before its steps", "job", job.ID, "err", err)
		r.carryingEnded(job.ID)
		return
	}
	if !r.spawn(ctx, func() { r.carryOut(ctx, carrying, job) }) {
		r.carryingEnded(job.ID)
	}
}

func (r *jobRunner) carryOut(
	ctx context.Context,
	carrying context.Context,
	job downloadjob.Job,
) {
	defer r.carryingEnded(job.ID)
	err := r.performers[job.Verb].CarryOut(carrying, job)
	if err == nil {
		r.finish(ctx, job, downloadjob.Ending{Outcome: downloadjob.StageDone})
		return
	}
	if ctx.Err() != nil {
		return
	}
	if carrying.Err() != nil {
		err = context.Cause(carrying)
	}
	r.fail(ctx, job, err)
}

func (r *jobRunner) carryingEnded(
	jobID string,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ended := r.carried[jobID]
	delete(r.carried, jobID)
	ended.cancel(nil)
	close(ended.ended)
}

func (r *jobRunner) Abandon(
	ns domain.Namespace,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, one := range r.carried {
		if one.ns != ns {
			continue
		}
		one.cancel(apperrors.ErrInterrupted)
	}
}

func (r *jobRunner) Concluded(
	ctx context.Context,
	jobID string,
) error {
	r.mu.Lock()
	one, carrying := r.carried[jobID]
	r.mu.Unlock()
	if !carrying {
		return nil
	}
	select {
	case <-one.ended:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
