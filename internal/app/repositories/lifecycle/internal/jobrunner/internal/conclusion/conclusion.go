package conclusion

import (
	"context"
	"errors"
<<<<<<< HEAD
	"fmt"
	"log/slog"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Conclusion interface {
	Conclude(
		ctx context.Context,
		job downloadjob.Job,
		reason error,
	) error
	GiveUp(
		ctx context.Context,
		job downloadjob.Job,
		reason error,
	) error
	EndedWell(
		ctx context.Context,
		job downloadjob.Job,
	) (bool, error)
	RecordSteps(
=======
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Conclusion interface {
	Done(
>>>>>>> 0bde1c23
		ctx context.Context,
		job downloadjob.Job,
	) error
}

type conclusion struct {
<<<<<<< HEAD
	queue      Queue
	runtime    Runtime
	concluders map[downloadjob.Verb]Concluder

	mu    sync.Mutex
	ended map[string]bool
=======
	queue     Queue
	finishers map[downloadjob.Verb]Finisher
>>>>>>> 0bde1c23
}

func New(
	queue Queue,
<<<<<<< HEAD
	runtime Runtime,
	concluders map[downloadjob.Verb]Concluder,
) Conclusion {
	return &conclusion{queue: queue, runtime: runtime, concluders: concluders, ended: map[string]bool{}}
}

func (c *conclusion) Conclude(
	ctx context.Context,
	job downloadjob.Job,
	reason error,
) error {
	stored, err := c.stored(ctx, job.ID)
	if err == nil && stored.Stage.Finished() {
		err = fmt.Errorf("conclude %s: %w", job.ID, apperrors.ErrDownloadFinished)
	}
	if err != nil {
		return err
	}
	isOver, err := c.EndedWell(ctx, job)
	if errors.Is(err, apperrors.ErrStateUnreadable) {
		return c.GiveUp(ctx, job, err)
	}
	if err == nil && !isOver {
		isOver, err = c.hasArrived(ctx, job, reason)
	}
	if err != nil {
		return err
	}
	if !isOver {
		return c.interrupt(ctx, job, reason)
	}
	if job.SwitchTo != "" {
		err = c.RecordSteps(ctx, job)
	}
	if err != nil {
		return err
	}
	err = c.record(ctx, job)
	if err != nil && !isLasting(err, job) {
		return &unfinishedError{cause: err}
	}
	if err != nil {
		slog.WarnContext(ctx, "job runner: a finished run could not be recorded", "job", job.ID, "ns", job.Namespace, "err", err)
		return c.finish(ctx, job, EndingOf(err))
	}
	return c.finish(ctx, job, downloadjob.Ending{Outcome: downloadjob.StageDone})
}

func (c *conclusion) hasArrived(
	ctx context.Context,
	job downloadjob.Job,
	reason error,
) (bool, error) {
	arriving, arrives := c.concluders[job.Verb].(Arriving)
	if !arrives || !errors.Is(reason, apperrors.ErrInterrupted) {
		return false, nil
	}
	return arriving.HasArrived(ctx, job)
}

func (c *conclusion) GiveUp(
	ctx context.Context,
	job downloadjob.Job,
	reason error,
) error {
	slog.ErrorContext(ctx, "job runner: how a job went can't be read", "job", job.ID, "ns", job.Namespace, "err", reason)
	if job.SwitchTo != "" {
		return c.interrupt(ctx, job, reason)
	}
	if err := c.restore(ctx, job); err != nil {
		slog.WarnContext(ctx, "job runner: what was installed is restored without its badge, or at the next start",
			"job", job.ID, "ns", job.Namespace, "err", err)
	}
	return c.finish(ctx, job, EndingOf(reason))
}

func (c *conclusion) RecordSteps(
	ctx context.Context,
	job downloadjob.Job,
) error {
	c.remember(job.ID)
	stored, err := c.stored(ctx, job.ID)
	if err != nil || stored.Stepped {
		return err
	}
	return c.queue.RecordSteps(context.WithoutCancel(ctx), job.ID)
}

func (c *conclusion) remember(
	jobID string,
) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ended[jobID] = true
}

func (c *conclusion) interrupt(
	ctx context.Context,
	job downloadjob.Job,
	reason error,
) error {
	ending, err := c.endingAfter(ctx, job, reason)
	if err != nil {
		return err
	}
	err = c.restore(ctx, job)
	if err != nil && !isLasting(err, job) {
		return &unfinishedError{cause: err}
	}
	if err != nil {
		slog.WarnContext(ctx, "job runner: what was installed could not be restored", "job", job.ID, "ns", job.Namespace, "err", err)
	}
	return c.finish(ctx, job, ending)
}

func (c *conclusion) endingAfter(
	ctx context.Context,
	job downloadjob.Job,
	reason error,
) (downloadjob.Ending, error) {
	if !errors.Is(reason, apperrors.ErrInterrupted) {
		return EndingOf(reason), nil
	}
	stored, err := c.stored(ctx, job.ID)
	if err != nil {
		return downloadjob.Ending{}, err
	}
	if stored.Reason == nil {
		return EndingOf(reason), nil
	}
	return *stored.Reason, nil
}

func (c *conclusion) stored(
	ctx context.Context,
	jobID string,
) (downloadjob.Job, error) {
	queue, err := c.queue.Queue(context.WithoutCancel(ctx))
	if err != nil {
		return downloadjob.Job{}, fmt.Errorf("read the job: %w", err)
	}
	job, _ := queue.Find(jobID)
	return job, nil
}

func (c *conclusion) restore(
	ctx context.Context,
	job downloadjob.Job,
) error {
	concluder := c.concluders[job.Verb]
	if concluder == nil {
		return nil
	}
	return concluder.Restore(ctx, job)
}

func (c *conclusion) record(
	ctx context.Context,
	job downloadjob.Job,
) error {
	concluder := c.concluders[job.Verb]
	if concluder == nil {
		return nil
	}
	stored, err := c.stored(ctx, job.ID)
	if err != nil {
		return err
	}
	job.WaitingFor = stored.WaitingFor
	return concluder.Record(ctx, job)
=======
	finishers map[downloadjob.Verb]Finisher,
) Conclusion {
	return &conclusion{queue: queue, finishers: finishers}
}

func (c *conclusion) Done(
	ctx context.Context,
	job downloadjob.Job,
) error {
	ctx = context.WithoutCancel(ctx)
	err := c.finish(ctx, job)
	if err != nil && !errors.Is(err, apperrors.ErrNotFound) {
		return &PostponedError{cause: err}
	}
	if err != nil {
		slog.WarnContext(ctx, "job runner: what a finished run leaves behind is gone", "job", job.ID, "ns", job.Namespace, "err", err)
	}
	return c.queue.Finish(ctx, job.ID, downloadjob.Ending{Outcome: downloadjob.StageDone})
>>>>>>> 0bde1c23
}

func (c *conclusion) finish(
	ctx context.Context,
	job downloadjob.Job,
<<<<<<< HEAD
	ending downloadjob.Ending,
) error {
	if err := c.queue.Finish(context.WithoutCancel(ctx), job.ID, ending); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.ended, job.ID)
	return nil
}

func isLasting(
	err error,
	job downloadjob.Job,
) bool {
	if IsLasting(err) {
		return true
	}
	if job.SwitchTo != "" {
		return false
	}
	return errors.Is(err, apperrors.ErrNotFound) ||
		errors.Is(err, apperrors.ErrInterrupted) ||
		errors.Is(err, apperrors.ErrFetchFailed) ||
		errors.Is(err, apperrors.ErrInvalidManifest) ||
		errors.Is(err, apperrors.ErrStateViolation)
}

func (c *conclusion) EndedWell(
	ctx context.Context,
	job downloadjob.Job,
) (bool, error) {
	if c.isKnownToHaveEnded(job.ID) {
		return true, nil
	}
	stored, err := c.stored(ctx, job.ID)
	if err != nil {
		return false, err
	}
	isOver := stored.Stepped
	if !isOver {
		isOver, err = c.returnedWell(ctx, job)
	}
	if err != nil || !isOver {
		return false, err
	}
	c.remember(job.ID)
	return true, nil
}

func (c *conclusion) isKnownToHaveEnded(
	jobID string,
) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ended[jobID]
}

func (c *conclusion) returnedWell(
	ctx context.Context,
	job downloadjob.Job,
) (bool, error) {
	for _, ns := range job.Names() {
		rt, err := c.runtime.GetRuntime(ctx, ns)
		if err != nil {
			return false, fmt.Errorf("get runtime of %s: %w", ns, err)
		}
		if isReturnOf(rt, job.ID) {
			return true, nil
		}
	}
	return false, nil
}

func isReturnOf(
	rt *domainRuntime.ArrowRuntime,
	jobID string,
) bool {
	if rt == nil || rt.Execution != nil && rt.Execution.JobID == jobID {
		return false
	}
	return rt.LastJobReturn.Succeeded() && rt.LastJobReturn.JobID == jobID
}

func IsLasting(
	err error,
) bool {
	lasting, isTold := errors.AsType[interface {
		error
		IsLasting() bool
	}](err)
	return isTold && lasting.IsLasting()
}

func EndingOf(
	reason error,
) downloadjob.Ending {
	if errors.Is(reason, downloadjob.ErrCancelled) {
		return downloadjob.Ending{Outcome: downloadjob.StageCancelled}
	}
	code, sentence, detail := apperrors.Describe(reason)
	return downloadjob.Ending{Outcome: downloadjob.StageFailed, Code: code, Message: sentence, Detail: detail}
=======
) error {
	finisher, finishes := c.finishers[job.Verb]
	if !finishes {
		return nil
	}
	return finisher.Finish(ctx, job)
>>>>>>> 0bde1c23
}
