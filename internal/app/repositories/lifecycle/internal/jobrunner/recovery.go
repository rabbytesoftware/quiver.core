package jobrunner

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (r *jobRunner) recover(
	ctx context.Context,
) error {
	queue, err := r.queue.Queue(context.WithoutCancel(ctx))
	if err != nil {
		return fmt.Errorf("recover: %w", err)
	}
	for _, job := range queue.Jobs {
		if err := r.recoverJob(ctx, job); err != nil {
			return fmt.Errorf("recover job %s: %w", job.ID, err)
		}
	}
	return nil
}

func (r *jobRunner) recoverJob(
	ctx context.Context,
	job downloadjob.Job,
) error {
	if job.Stage == downloadjob.StageDownloading {
		return r.queue.Advance(context.WithoutCancel(ctx), job.ID, downloadjob.StageQueued)
	}
	if job.Stage != downloadjob.StageInstalling {
		return nil
	}
	rt, err := r.runtime.GetRuntime(ctx, job.Namespace)
	if err != nil {
		return err
	}
	if endedWell(rt, job.ID) {
		return r.queue.Finish(context.WithoutCancel(ctx), job.ID, downloadjob.Ending{Outcome: downloadjob.StageDone})
	}
	r.fail(ctx, job, fmt.Errorf("install the files of %s: %w", job.Namespace, apperrors.ErrInterrupted))
	return nil
}

func endedWell(
	rt *domainRuntime.ArrowRuntime,
	jobID string,
) bool {
	if rt == nil || rt.LastReturn == nil {
		return false
	}
	return rt.LastReturn.JobID == jobID && rt.LastReturn.Outcome == domainRuntime.ExecutionOutcomeSuccess
}
