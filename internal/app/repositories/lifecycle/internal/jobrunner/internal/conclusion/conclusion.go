package conclusion

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type Conclusion interface {
	Conclude(
		ctx context.Context,
		job downloadjob.Job,
	) error
	EndedWell(
		ctx context.Context,
		job downloadjob.Job,
	) (bool, error)
}

type conclusion struct {
	queue      Queue
	runtime    Runtime
	concluders map[downloadjob.Verb]Concluder
}

func New(
	queue Queue,
	runtime Runtime,
	concluders map[downloadjob.Verb]Concluder,
) Conclusion {
	return &conclusion{queue: queue, runtime: runtime, concluders: concluders}
}

func (c *conclusion) Conclude(
	ctx context.Context,
	job downloadjob.Job,
) error {
	isOver, err := c.EndedWell(ctx, job)
	if err != nil {
		return err
	}
	if !isOver {
		return c.interrupt(ctx, job)
	}
	err = c.record(ctx, job)
	if err != nil && !isLasting(err, job) {
		return &unfinishedError{cause: err}
	}
	if err != nil {
		slog.WarnContext(ctx, "job runner: a finished run could not be recorded", "job", job.ID, "ns", job.Namespace, "err", err)
		return c.finish(ctx, job, Failure(err))
	}
	return c.finish(ctx, job, downloadjob.Ending{Outcome: downloadjob.StageDone})
}

func (c *conclusion) interrupt(
	ctx context.Context,
	job downloadjob.Job,
) error {
	err := c.restore(ctx, job)
	if err != nil && !isLasting(err, job) {
		return &unfinishedError{cause: err}
	}
	if err != nil {
		slog.WarnContext(ctx, "job runner: what was installed could not be restored", "job", job.ID, "ns", job.Namespace, "err", err)
	}
	return c.finish(ctx, job, Failure(apperrors.ErrInterrupted))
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
	return concluder.Record(ctx, job)
}

func (c *conclusion) finish(
	ctx context.Context,
	job downloadjob.Job,
	ending downloadjob.Ending,
) error {
	return c.queue.Finish(context.WithoutCancel(ctx), job.ID, ending)
}

func isLasting(
	err error,
	job downloadjob.Job,
) bool {
	if job.SwitchTo != "" {
		return false
	}
	return errors.Is(err, apperrors.ErrNotFound) ||
		errors.Is(err, apperrors.ErrFetchFailed) ||
		errors.Is(err, apperrors.ErrInvalidManifest) ||
		errors.Is(err, apperrors.ErrStateViolation)
}

func (c *conclusion) EndedWell(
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
	return rt != nil && rt.LastReturn.Succeeded() && rt.LastReturn.JobID == jobID
}

func Failure(
	reason error,
) downloadjob.Ending {
	code, sentence, detail := apperrors.Describe(reason)
	return downloadjob.Ending{Outcome: downloadjob.StageFailed, Code: code, Message: sentence, Detail: detail}
}
