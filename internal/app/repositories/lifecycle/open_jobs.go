package lifecycle

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type openJobs struct {
	queue   Queue
	runtime Runtime
	jobs    jobrunner.JobRunner
}

func (o *openJobs) awaitConcluded(
	ctx context.Context,
	open downloadjob.Job,
) (job downloadjob.Job, found bool, err error) {
	rt, err := o.runtime.GetRuntime(ctx, open.Namespace)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("get runtime of %s: %w", open.Namespace, err)
	}
	if rt == nil || !rt.State.IsInstalled() || open.Verb != downloadjob.VerbInstall {
		return open, true, nil
	}
	hasRun := rt.LastReturn != nil && rt.LastReturn.JobID == open.ID
	if hasRun {
		err = o.jobs.AwaitOver(ctx, open.ID)
	}
	if err != nil {
		return downloadjob.Job{}, false, err
	}
	job, found, err = o.queue.Find(ctx, open.Namespace)
	if err != nil || !found || job.ID != open.ID {
		return job, found, err
	}
	return downloadjob.Job{}, false, fmt.Errorf("%s has an open job: %w", open.Namespace, apperrors.ErrDownloadAlreadyInstalling)
}
