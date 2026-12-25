package conclusion

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func (c *conclusion) ConcludeLeft(
	ctx context.Context,
	job downloadjob.Job,
) error {
	adopter, adopts := c.concluders[job.Verb].(Adopter)
	if !adopts || !adopter.IsAdopted(job) {
		return c.Conclude(ctx, job, apperrors.ErrInterrupted)
	}
	rt, err := c.runtime.GetRuntime(ctx, job.Namespace)
	if errors.Is(err, apperrors.ErrStateUnreadable) {
		return c.GiveUp(ctx, job, err)
	}
	if err != nil {
		return fmt.Errorf("get runtime of %s: %w", job.Namespace, err)
	}
	wasReset := rt == nil
	if wasReset {
		return c.Conclude(ctx, job, apperrors.ErrInterrupted)
	}
	if !adopter.IsDecided(job) {
		return ErrUndecided
	}
	return c.recordAndFinish(ctx, job)
}
