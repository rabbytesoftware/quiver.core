package lifecycle

import (
	"context"
	"fmt"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type openJobs struct {
	queue   Queue
	runtime Runtime
	jobs    jobrunner.JobRunner
}

func (o *openJobs) findUnlessOver(
	ctx context.Context,
	ns domain.Namespace,
) (job downloadjob.Job, found bool, err error) {
	job, found, err = o.queue.Find(ctx, ns)
	if err != nil || !found {
		return job, found, err
	}
	rt, err := o.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("get runtime of %s: %w", ns, err)
	}
	hasRun := rt != nil && rt.LastReturn != nil && rt.LastReturn.JobID == job.ID
	if !hasRun {
		return job, true, nil
	}
	if err := o.jobs.AwaitOver(ctx, job.ID); err != nil {
		return downloadjob.Job{}, false, err
	}
	return o.queue.Find(ctx, ns)
}
