package retarget

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/moving"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/rest"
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
	left := r.stepping.Enter(job, stop)
	return doing, sync.OnceFunc(func() {
		left()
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
		return nil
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
	r.takeBack(ctx, job)
	r.letGo(ctx, job, job.Namespace)
}

func (r *retarget) takeBack(
	ctx context.Context,
	job downloadjob.Job,
) {
	rt, err := r.runtime.GetRuntime(ctx, job.Namespace)
	if err == nil {
		pending := rt.PendingDeps()
		err = r.moving.TakeAway(ctx, job.Namespace, pending.Unkept(), pending.KeptDeps)
	}
	if err != nil {
		slog.WarnContext(ctx, "switch: take away what was installed only for it", "ns", job.Namespace, "err", err)
	}
}

func (r *retarget) Record(
	ctx context.Context,
	job downloadjob.Job,
) error {
	letBack, err := rest.Await(ctx, job, r.grip, r.runtime)
	if err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	defer letBack()
	err = r.move(ctx, job)
	if _, isAbandoned := errors.AsType[*moving.AbandonedError](err); isAbandoned {
		r.undo(ctx, job)
		return fmt.Errorf("switch: %w", err)
	}
	if err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	r.letGo(ctx, job, job.SwitchTo)
	if err := r.arrow.RecordUsage(ctx, job.SwitchTo); err != nil {
		slog.WarnContext(ctx, "switch: measure the folder", "ns", job.SwitchTo, "err", err)
	}
	return nil
}

func (r *retarget) move(
	ctx context.Context,
	job downloadjob.Job,
) error {
	return r.moving.GoOn(ctx, job, func(ctx context.Context) (models.Release, error) {
		target, err := r.versions.Of(ctx, job)
		if err != nil {
			return models.Release{}, err
		}
		return releaseOf(target), nil
	})
}

func (r *retarget) letGo(
	ctx context.Context,
	job downloadjob.Job,
	ns domain.Namespace,
) {
	r.grip.Release(job.ID)
	if err := r.runtime.ReconcileVersionBadge(ctx, ns); err != nil {
		slog.WarnContext(ctx, "switch: reconcile the badge", "ns", ns, "err", err)
	}
	if job.Needed {
		r.deps.TakeUnneeded(ctx, ns)
	}
}
