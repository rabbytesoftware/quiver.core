package jobrunner

import (
	"context"
	"errors"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type conclusion struct {
	queue      Queue
	performers map[downloadjob.Verb]Performer
}

func (c *conclusion) done(
	ctx context.Context,
	job downloadjob.Job,
) error {
	ctx = context.WithoutCancel(ctx)
	err := c.finish(ctx, job)
	if err != nil && !errors.Is(err, apperrors.ErrNotFound) {
		return &postponedError{cause: err}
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
	finisher, finishes := c.performers[job.Verb].(Finisher)
	if !finishes {
		return nil
	}
	return finisher.Finish(ctx, job)
}
