package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const conclusionGrace = time.Second

func (l *lifecycle) unfinished(
	ctx context.Context,
	ns domain.Namespace,
) (downloadjob.Job, bool, error) {
	job, found, err := l.queue.Find(ctx, ns)
	if err != nil || !found || job.Stage != downloadjob.StageInstalling {
		return job, found, err
	}
	rt, err := l.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("get runtime of %s: %w", ns, err)
	}
	ranAlready := rt != nil && rt.LastReturn != nil && rt.LastReturn.JobID == job.ID
	if !ranAlready {
		return job, true, nil
	}
	if err := l.concluded(ctx, job); err != nil {
		return downloadjob.Job{}, false, err
	}
	return l.queue.Find(ctx, ns)
}

func (l *lifecycle) concluded(
	ctx context.Context,
	job downloadjob.Job,
) error {
	waiting, cancel := context.WithTimeout(ctx, conclusionGrace)
	defer cancel()
	err := l.jobs.Concluded(waiting, job.ID)
	if err == nil {
		return nil
	}
	if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("the last %s of %s is not recorded yet: %w", job.Verb, job.Namespace, apperrors.ErrStateViolation)
	}
	return fmt.Errorf("wait for the end of job %s: %w", job.ID, err)
}
