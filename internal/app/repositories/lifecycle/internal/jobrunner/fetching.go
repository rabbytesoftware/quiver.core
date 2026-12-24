package jobrunner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (r *jobRunner) stopReplaced(
	queue downloadjob.Queue,
) (ending bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	front, waiting := queue.Front()
	if r.fetching != nil && (queue.Paused || !waiting || !r.fetching.isFor(front.ID)) {
		r.fetching.stop()
		ending = true
	}
	sizesAnother := r.sizing != nil && !r.sizing.isFor(front.ID)
	if sizesAnother && (!waiting || r.unsized(front)) {
		r.sizing.stop()
		ending = true
	}
	return ending
}

func (r *jobRunner) requeueReplaced(
	ctx context.Context,
	queue downloadjob.Queue,
) error {
	front, _ := queue.Front()
	for _, job := range queue.Waiting() {
		if job.Stage != downloadjob.StageDownloading || job.ID == front.ID {
			continue
		}
		if err := r.queue.Advance(context.WithoutCancel(ctx), job.ID, downloadjob.StageQueued); err != nil {
			return err
		}
	}
	return nil
}

func (r *jobRunner) fetchFront(
	ctx context.Context,
	queue downloadjob.Queue,
) {
	front, waiting := queue.Front()
	if queue.Paused || !waiting {
		return
	}
	known, ready := r.readyToFetch(front.ID)
	if !ready {
		return
	}
	if err := r.enterDownloading(ctx, front); err != nil {
		slog.WarnContext(ctx, "job runner: start a download", "job", front.ID, "err", err)
		return
	}
	fetching, stop := context.WithCancel(ctx)
	r.mu.Lock()
	r.fetching = &task{jobID: front.ID, stop: stop}
	r.mu.Unlock()
	r.spawn(ctx, func() { r.download(ctx, fetching, front, known) })
}

func (r *jobRunner) readyToFetch(
	jobID string,
) (known sizes, ready bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	known, sized := r.sized[jobID]
	return known, sized && r.fetching == nil && r.carried[jobID] == nil
}

func (r *jobRunner) enterDownloading(
	ctx context.Context,
	job downloadjob.Job,
) error {
	if job.Stage == downloadjob.StageDownloading {
		return nil
	}
	return r.queue.Advance(context.WithoutCancel(ctx), job.ID, downloadjob.StageDownloading)
}

func (r *jobRunner) download(
	ctx context.Context,
	fetching context.Context,
	job downloadjob.Job,
	known sizes,
) {
	err := r.fetch(fetching, job, known)
	stopped := fetching.Err() != nil
	defer r.fetchingEnded()
	if stopped {
		return
	}
	if err == nil {
		r.follow(ctx, fetching, job)
		return
	}
	if errors.Is(err, apperrors.ErrChecksumMismatch) && r.first(r.refreshed, job.ID) {
		err = r.performers[job.Verb].Refresh(fetching, job)
	}
	if err != nil && fetching.Err() == nil {
		r.fail(ctx, job, err)
	}
}

func (r *jobRunner) fetchingEnded() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fetching.stop()
	r.fetching = nil
}

func (r *jobRunner) first(
	times map[string]bool,
	jobID string,
) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if times[jobID] {
		return false
	}
	times[jobID] = true
	delete(r.sized, jobID)
	return true
}

func (r *jobRunner) fetch(
	ctx context.Context,
	job downloadjob.Job,
	known sizes,
) error {
	orders, err := r.performers[job.Verb].Orders(ctx, job)
	if err != nil {
		return err
	}
	sofar := known.of(orders)
	for _, order := range orders {
		sofar, err = r.fetchOne(ctx, job, order, sofar)
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *jobRunner) fetchOne(
	ctx context.Context,
	job downloadjob.Job,
	order domainRuntime.RunOrder,
	sofar sizes,
) (sizes, error) {
	err := r.runtime.Fetch(ctx, order, func(progress downloadjob.Progress) {
		sofar = sofar.with(order.Namespace, progress)
		r.queue.Report(context.WithoutCancel(ctx), job.ID, sofar.progress())
	})
	return sofar, err
}

func (r *jobRunner) follow(
	ctx context.Context,
	fetching context.Context,
	job downloadjob.Job,
) {
	target, moved, err := r.performers[job.Verb].Judge(fetching, job)
	if fetching.Err() != nil {
		return
	}
	if err == nil && moved {
		err = r.replan(fetching, job, target)
	}
	if err != nil {
		r.fail(ctx, job, err)
		return
	}
	if !moved {
		r.install(ctx, job)
	}
}

func (r *jobRunner) replan(
	ctx context.Context,
	job downloadjob.Job,
	target domain.Available,
) error {
	if !r.first(r.replanned, job.ID) {
		return fmt.Errorf("download %s: %w", job.Namespace, apperrors.ErrReleaseMoved)
	}
	return r.queue.Replan(context.WithoutCancel(ctx), job.ID, target, job.Retired)
}
