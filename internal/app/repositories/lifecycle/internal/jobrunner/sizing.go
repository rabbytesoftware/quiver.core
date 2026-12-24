package jobrunner

import (
	"context"
	"log/slog"
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func (r *jobRunner) sizeNext(
	ctx context.Context,
	queue downloadjob.Queue,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sizing != nil {
		return
	}
	waiting := queue.Waiting()
	at := slices.IndexFunc(waiting, r.unsized)
	if at < 0 {
		return
	}
	asking, stop := context.WithCancel(ctx)
	r.sizing = &task{jobID: waiting[at].ID, stop: stop}
	r.spawn(ctx, func() { r.size(ctx, asking, waiting[at]) })
}

func (r *jobRunner) unsized(
	job downloadjob.Job,
) bool {
	_, sized := r.sized[job.ID]
	return !sized && !r.fetching.isFor(job.ID)
}

func (r *jobRunner) size(
	ctx context.Context,
	asking context.Context,
	job downloadjob.Job,
) {
	found, err := r.askSizes(asking, job)
	stopped := asking.Err() != nil
	defer r.sizingEnded(job.ID, found, stopped)
	if stopped {
		return
	}
	if err != nil {
		slog.WarnContext(ctx, "job runner: ask how big a job is", "job", job.ID, "ns", job.Namespace, "err", err)
		return
	}
	progress := found.progress()
	if progress.Files == 0 {
		r.install(ctx, job)
		return
	}
	r.queue.Report(context.WithoutCancel(ctx), job.ID, progress)
}

func (r *jobRunner) sizingEnded(
	jobID string,
	found sizes,
	stopped bool,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sizing.stop()
	r.sizing = nil
	if !stopped {
		r.sized[jobID] = found
	}
}

func (r *jobRunner) askSizes(
	ctx context.Context,
	job downloadjob.Job,
) (sizes, error) {
	orders, err := r.performers[job.Verb].Orders(ctx, job)
	if err != nil {
		return nil, err
	}
	found := make(sizes, len(orders))
	for _, order := range orders {
		found[order.Namespace], err = r.runtime.FetchSize(ctx, order)
		if err != nil {
			return nil, err
		}
	}
	return found, nil
}
