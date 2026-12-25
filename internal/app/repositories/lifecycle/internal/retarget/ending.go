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

func (r *retarget) LetGo(
	jobID string,
) {
	r.grip.Release(jobID)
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
	return rt != nil && rt.LastJobReturn.Succeeded() && rt.LastJobReturn.JobID == jobID
}

func (r *retarget) Restore(
	ctx context.Context,
	job downloadjob.Job,
) error {
	isDone, err := r.endsWell(ctx, job)
	if err != nil && !errors.Is(err, apperrors.ErrStateUnreadable) {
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
	names, kept, err := r.addedOnlyForIt(ctx, job)
	if err == nil {
		err = r.moving.TakeAway(ctx, job.Namespace, names, kept)
	}
	if err != nil {
		slog.WarnContext(ctx, "switch: take away what was installed only for it", "ns", job.Namespace, "err", err)
	}
}

func (r *retarget) addedOnlyForIt(
	ctx context.Context,
	job downloadjob.Job,
) (names, kept []domain.Namespace, err error) {
	rt, err := r.runtime.GetRuntime(ctx, job.Namespace)
	if err != nil {
		return nil, nil, fmt.Errorf("get runtime of %s: %w", job.Namespace, err)
	}
	if rt != nil {
		pending := rt.PendingDeps()
		return pending.Unkept(), pending.KeptDeps, nil
	}
	_, names, _, err = r.compare(ctx, job)
	return names, nil, err
}

func (r *retarget) Record(
	ctx context.Context,
	job downloadjob.Job,
) error {
	letBack, err := rest.Await(ctx, job, r.grip, r.runtime, r.waits)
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
		if err := r.requireState(ctx, job); err != nil {
			return models.Release{}, err
		}
		target, err := r.versions.Of(ctx, job)
		if err != nil {
			return models.Release{}, err
		}
		return releaseOf(target), nil
	})
}

func (r *retarget) requireState(
	ctx context.Context,
	job downloadjob.Job,
) error {
	for _, ns := range job.Names() {
		rt, err := r.runtime.GetRuntime(ctx, ns)
		if err != nil {
			return fmt.Errorf("get runtime of %s: %w", ns, err)
		}
		if rt != nil && rt.State.IsInstalled() {
			return nil
		}
	}
	return fmt.Errorf("nothing says any more what is installed of %s: %w", job.Namespace, apperrors.ErrNotFound)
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
