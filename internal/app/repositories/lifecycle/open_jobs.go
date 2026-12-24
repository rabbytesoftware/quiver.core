package lifecycle

import (
	"context"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type openJobs struct {
	queue   Queue
	runtime Runtime
}

func (o *openJobs) answering(
	ctx context.Context,
	ns domain.Namespace,
	verb downloadjob.Verb,
) (job downloadjob.Job, found bool, err error) {
	queue, err := o.queue.Queue(ctx)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("find the job of %s: %w", ns, err)
	}
	open := queue.Open(ns)
	same := slices.IndexFunc(open, func(job downloadjob.Job) bool { return job.Verb == verb })
	if same >= 0 {
		return open[same], true, nil
	}
	if len(open) == 0 {
		return downloadjob.Job{}, false, nil
	}
	return o.unlessItIsOver(ctx, open[0])
}

func (o *openJobs) unlessItIsOver(
	ctx context.Context,
	open downloadjob.Job,
) (job downloadjob.Job, found bool, err error) {
	rt, err := o.runtime.GetRuntime(ctx, open.Namespace)
	if err != nil {
		return downloadjob.Job{}, false, fmt.Errorf("get runtime of %s: %w", open.Namespace, err)
	}
	addsWhatIsMissing := rt != nil && rt.State.IsInstalled() && open.Verb == downloadjob.VerbInstall
	if !addsWhatIsMissing && !hasRun(rt, open) {
		return open, true, nil
	}
	if open.Stage.Waiting() {
		return downloadjob.Job{}, false, fmt.Errorf("%s has an open job: %w", open.Namespace, apperrors.ErrDownloadAlreadyInstalling)
	}
	return downloadjob.Job{}, false, nil
}

func hasRun(
	rt *domainRuntime.ArrowRuntime,
	job downloadjob.Job,
) bool {
	return rt != nil && rt.LastJobReturn != nil && rt.LastJobReturn.JobID == job.ID
}
