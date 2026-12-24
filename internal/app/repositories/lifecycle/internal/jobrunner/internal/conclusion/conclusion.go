package conclusion

import (
	"context"
	"errors"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type Conclusion interface {
	Done(
		ctx context.Context,
		job downloadjob.Job,
	) error
}

type conclusion struct {
	queue     Queue
	finishers map[downloadjob.Verb]Finisher
}

func New(
	queue Queue,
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
}

func (c *conclusion) finish(
	ctx context.Context,
	job downloadjob.Job,
) error {
	finisher, finishes := c.finishers[job.Verb]
	if !finishes {
		return nil
	}
	return finisher.Finish(ctx, job)
}
