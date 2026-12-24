package retarget

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (r *retarget) Cancel(
	jobID string,
) (isCancelled bool) {
	return r.stepping.Cancel(jobID)
}

func (r *retarget) enter(
	ctx context.Context,
	job downloadjob.Job,
) (doing context.Context, leave func()) {
	doing, stop := context.WithCancelCause(ctx)
	r.stepping.Enter(job, stop)
	return doing, sync.OnceFunc(func() {
		r.stepping.Leave(job.ID)
		stop(nil)
	})
}

func isCancelled(
	doing context.Context,
) bool {
	return errors.Is(context.Cause(doing), downloadjob.ErrCancelled)
}

func (r *retarget) cancelled(
	ctx context.Context,
	job downloadjob.Job,
) error {
	isDone, err := r.endsWell(ctx, job)
	if err == nil && isDone {
		return r.Record(ctx, job)
	}
	return errors.Join(fmt.Errorf("switch: %w", downloadjob.ErrCancelled), err)
}

func (r *retarget) endsWell(
	ctx context.Context,
	job downloadjob.Job,
) (bool, error) {
	if err := r.runtime.EndRuns(ctx, job.ID); err != nil {
		return false, err
	}
	rt, err := r.runtime.GetRuntime(ctx, job.Namespace)
	if err != nil {
		return false, fmt.Errorf("read how %s ended: %w", job.Namespace, err)
	}
	return hasEndedWell(rt, job.ID), nil
}

func hasEndedWell(
	rt *domainRuntime.ArrowRuntime,
	jobID string,
) bool {
	return rt != nil && rt.LastReturn.Succeeded() && rt.LastReturn.JobID == jobID
}

func (r *retarget) Restore(
	ctx context.Context,
	job downloadjob.Job,
) error {
	isDone, err := r.endsWell(ctx, job)
	if err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	if isDone {
		return fmt.Errorf("switch: %w", apperrors.NewStateViolation("undo the switch", "updated already"))
	}
	r.undo(ctx, job)
	return nil
}

func (r *retarget) undo(
	ctx context.Context,
	job downloadjob.Job,
) {
	_, added, _, err := r.compare(ctx, job)
	if err != nil {
		slog.WarnContext(ctx, "switch: what was installed only for it can't be told, it stays", "ns", job.Namespace, "err", err)
	}
	if len(added) > 0 {
		r.takeBack(ctx, job, added)
	}
	r.letGo(ctx, job, job.Namespace)
}

func (r *retarget) takeBack(
	ctx context.Context,
	job downloadjob.Job,
	added []domain.Namespace,
) {
	rt, err := r.runtime.GetRuntime(ctx, job.Namespace)
	if err == nil {
		err = r.moving.TakeAway(ctx, job.Namespace, added, rt.PendingDeps())
	}
	if err != nil {
		slog.WarnContext(ctx, "switch: take away what was installed only for it", "ns", job.Namespace, "added", added, "err", err)
	}
}
