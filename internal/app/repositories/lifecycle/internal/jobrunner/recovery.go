package jobrunner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner/internal/gate"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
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
	holding Holding
	lives   func(
		ctx context.Context,
		job downloadjob.Job,
	) (bool, error)
	waiting    map[string]downloadjob.Job
	turns      map[string]func()
	unrestored []domain.Namespace
	done       bool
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
	holding Holding,
	lives func(
		ctx context.Context,
		job downloadjob.Job,
	) (bool, error),
) *recovery {
	return &recovery{
		ledger: ledger, queue: queue, runtime: runtime, performers: performers, finishWell: finishWell, gate: entrance,
		holding: holding, lives: lives, waiting: map[string]downloadjob.Job{}, turns: map[string]func(){},
	}
}

func (r *recovery) recover(
	ctx context.Context,
	queue downloadjob.Queue,
) {
	r.done = true
	r.restoreLeft(ctx, queue)
	for _, job := range queue.Jobs {
		if job.Stage.Finished() {
			continue
		}
		r.recoverJob(ctx, job)
	}
}

func (r *recovery) restoreLeft(
	ctx context.Context,
	queue downloadjob.Queue,
) {
	for _, ns := range r.holding.Unrestored() {
		job, found := queue.Unfinished(ns)
		if found && job.Stage == downloadjob.StageInstalling {
			continue
		}
		r.restoreOnce(ctx, ns)
	}
}

func (r *recovery) restoreOnce(
	ctx context.Context,
	ns domain.Namespace,
) {
	rt, err := r.runtime.GetRuntime(ctx, ns)
	if err == nil && isBeingChanged(rt) {
		r.unrestored = append(r.unrestored, ns)
		return
	}
	if err == nil || errors.Is(err, apperrors.ErrStateUnreadable) {
		err = r.restore(ctx, downloadjob.Job{Namespace: ns, Verb: downloadjob.VerbUpdate})
	}
	if err != nil {
		slog.WarnContext(ctx, "job runner: what was installed could not be restored, trying again at the next start",
			"ns", ns, "err", err)
	}
}

func (r *recovery) restoreWaiting(
	ctx context.Context,
) (hasRestored bool) {
	unrestored := r.unrestored
	r.unrestored = nil
	for _, ns := range unrestored {
		r.restoreOnce(ctx, ns)
	}
	return len(r.unrestored) < len(unrestored)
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
	leave, entered, err := r.enter(ctx, job)
	if err != nil {
		return err
	}
	if !entered {
		r.waiting[job.ID] = job
		return nil
	}
	mayLive, err := r.conclude(ctx, job)
	if mayLive && !isRefusal(err) {
		r.turns[job.ID] = leave
		return err
	}
	leave()
	return err
}

func (r *recovery) enter(
	ctx context.Context,
	job downloadjob.Job,
) (leave func(), entered bool, err error) {
	leave, isKept := r.turns[job.ID]
	if !isKept {
		return r.gate.Enter(ctx, job)
	}
	delete(r.turns, job.ID)
	return leave, true, nil
}

func (r *recovery) conclude(
	ctx context.Context,
	job downloadjob.Job,
) (mayLive bool, err error) {
	rt, err := r.runtime.GetRuntime(ctx, job.Namespace)
	if err != nil && !errors.Is(err, apperrors.ErrStateUnreadable) {
		return true, fmt.Errorf("get runtime of %s: %w", job.Namespace, err)
	}
	if err == nil && ranThrough(rt, job.ID) {
		return false, r.recordDone(ctx, job)
	}
	lives, err := r.lives(ctx, job)
	if errors.Is(err, apperrors.ErrStateUnreadable) {
		return false, r.giveUp(ctx, job, err)
	}
	if err != nil {
		return true, err
	}
	if lives {
		r.ledger.await(job.ID, r.concluding(job))
		return true, nil
	}
	rt, err = r.runtime.GetRuntime(ctx, job.Namespace)
	if err != nil {
		return false, fmt.Errorf("get runtime of %s: %w", job.Namespace, err)
	}
	if ranThrough(rt, job.ID) {
		return false, r.recordDone(ctx, job)
	}
	return false, r.interrupt(ctx, job)
}

func (r *recovery) recordDone(
	ctx context.Context,
	job downloadjob.Job,
) error {
	err := r.record(ctx, job)
	if err != nil && !isLasting(err) {
		return err
	}
	if err != nil {
		slog.WarnContext(ctx, "job runner: a finished run could not be recorded", "job", job.ID, "ns", job.Namespace, "err", err)
		return r.finish(ctx, job, failureOf(err))
	}
	return r.finishWell(ctx, job)
}

func (r *recovery) concluding(
	job downloadjob.Job,
) func(ctx context.Context) error {
	return func(ctx context.Context) error { return r.concludeInTurn(ctx, job) }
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

func (r *recovery) giveUp(
	ctx context.Context,
	job downloadjob.Job,
	reason error,
) error {
	slog.ErrorContext(ctx, "job runner: how a job went can't be read", "job", job.ID, "ns", job.Namespace, "err", reason)
	if err := r.restore(ctx, job); err != nil {
		slog.WarnContext(ctx, "job runner: what was installed is restored without its badge, or at the next start",
			"job", job.ID, "ns", job.Namespace, "err", err)
	}
	return r.finish(ctx, job, failureOf(reason))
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
		errors.Is(err, apperrors.ErrInterrupted) ||
		errors.Is(err, apperrors.ErrFetchFailed) ||
		errors.Is(err, apperrors.ErrInvalidManifest) ||
		errors.Is(err, apperrors.ErrStateViolation)
}

func isBeingChanged(
	rt *domainRuntime.ArrowRuntime,
) bool {
	return rt != nil && (rt.State == domain.ArrowStateUpdating || rt.State == domain.ArrowStateUninstalling)
}

func ranThrough(
	rt *domainRuntime.ArrowRuntime,
	jobID string,
) bool {
	if rt == nil || rt.Execution != nil && rt.Execution.JobID == jobID {
		return false
	}
	return rt.LastJobReturn.Succeeded() && rt.LastJobReturn.JobID == jobID
}
