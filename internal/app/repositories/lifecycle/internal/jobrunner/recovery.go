package jobrunner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner/internal/gate"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type recovery struct {
	ledger     *ledger
	queue      Queue
	runtime    Runtime
	performers map[downloadjob.Verb]Performer
	finishWell func(
		ctx context.Context,
		job downloadjob.Job,
	) error
	gate    *gate.Gate
	waiting map[string]downloadjob.Job
	done    bool
}

func newRecovery(
	ledger *ledger,
	queue Queue,
	runtime Runtime,
	performers map[downloadjob.Verb]Performer,
	finishWell func(
		ctx context.Context,
		job downloadjob.Job,
	) error,
	entrance *gate.Gate,
) *recovery {
	return &recovery{
		ledger: ledger, queue: queue, runtime: runtime, performers: performers, finishWell: finishWell, gate: entrance,
		waiting: map[string]downloadjob.Job{},
	}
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
		r.write(ctx, job, r.concludeInTurn)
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

func (r *recovery) goOn(
	ctx context.Context,
) {
	for jobID, job := range r.waiting {
		if !r.gate.IsFree(ctx, job) {
			continue
		}
		delete(r.waiting, jobID)
		r.write(ctx, job, r.concludeInTurn)
	}
}

func (r *recovery) concludeInTurn(
	ctx context.Context,
	job downloadjob.Job,
) error {
	leave, entered, err := r.gate.Enter(ctx, job)
	if err != nil {
		return err
	}
	if !entered {
		r.waiting[job.ID] = job
		return nil
	}
	defer leave()
	return r.conclude(ctx, job)
}

func (r *recovery) conclude(
	ctx context.Context,
	job downloadjob.Job,
) error {
	rt, err := r.runtime.GetRuntime(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("get runtime of %s: %w", job.Namespace, err)
	}
	if !endedWell(rt, job.ID) {
		return r.interrupt(ctx, job)
	}
	err = r.record(ctx, job)
	if err != nil && !isLasting(err) {
		return err
	}
	if err != nil {
		slog.WarnContext(ctx, "job runner: a finished run could not be recorded", "job", job.ID, "ns", job.Namespace, "err", err)
		return r.finish(ctx, job, failureOf(err))
	}
	return r.finishWell(ctx, job)
}

func (r *recovery) interrupt(
	ctx context.Context,
	job downloadjob.Job,
) error {
	err := r.restore(ctx, job)
	if err != nil && !isLasting(err) {
		return err
	}
	if err != nil {
		slog.WarnContext(ctx, "job runner: what was installed could not be restored", "job", job.ID, "ns", job.Namespace, "err", err)
	}
	return r.finish(ctx, job, failureOf(apperrors.ErrInterrupted))
}

func (r *recovery) restore(
	ctx context.Context,
	job downloadjob.Job,
) error {
	concluder, concludes := r.performers[job.Verb].(Concluder)
	if !concludes {
		return nil
	}
	return concluder.Restore(ctx, job)
}

func (r *recovery) record(
	ctx context.Context,
	job downloadjob.Job,
) error {
	concluder, concludes := r.performers[job.Verb].(Concluder)
	if !concludes {
		return nil
	}
	return concluder.Record(ctx, job)
}

func (r *recovery) finish(
	ctx context.Context,
	job downloadjob.Job,
	ending downloadjob.Ending,
) error {
	return r.queue.Finish(context.WithoutCancel(ctx), job.ID, ending)
}

func isLasting(
	err error,
) bool {
	return errors.Is(err, apperrors.ErrNotFound) ||
		errors.Is(err, apperrors.ErrFetchFailed) ||
		errors.Is(err, apperrors.ErrInvalidManifest) ||
		errors.Is(err, apperrors.ErrStateViolation)
}

func endedWell(
	rt *domainRuntime.ArrowRuntime,
	jobID string,
) bool {
	return rt != nil && rt.LastReturn.Succeeded() && rt.LastReturn.JobID == jobID
}
