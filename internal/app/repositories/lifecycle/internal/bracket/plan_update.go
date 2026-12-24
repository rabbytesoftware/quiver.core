package bracket

import (
	"context"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (u *updater) PlanUpdate(
	ctx context.Context,
	ns domain.Namespace,
	vars map[string]string,
) (target domain.Available, ahead bool, err error) {
	if err := u.requireSettled(ctx, ns); err != nil {
		return domain.Available{}, false, err
	}
	state, err := u.runtime.GetState(ctx, ns)
	if err != nil {
		return domain.Available{}, false, fmt.Errorf("update: get state: %w", err)
	}
	if !updatable(state) {
		return domain.Available{}, false, fmt.Errorf("update: %w", apperrors.NewStateViolation("update", string(state)))
	}

	available, err := u.arrow.CheckAvailable(ctx, ns)
	if err != nil {
		return domain.Available{}, false, fmt.Errorf("update: %w", err)
	}
	if available == nil {
		return domain.Available{}, false, nil
	}
	order, err := u.orderAt(ctx, downloadjob.Job{Namespace: ns, Target: *available, Variables: vars})
	if err != nil {
		return domain.Available{}, false, err
	}
	if err := u.runtime.Prepare(ctx, order); err != nil {
		return domain.Available{}, false, fmt.Errorf("update: %w", err)
	}
	return *available, true, nil
}

func (u *updater) orderAt(
	ctx context.Context,
	job downloadjob.Job,
) (domainRuntime.RunOrder, error) {
	manifest, err := u.arrow.ManifestAt(ctx, job.Namespace, job.Target)
	if err != nil {
		u.rejudge(ctx, job.Namespace)
		return domainRuntime.RunOrder{}, fmt.Errorf("update: %w", err)
	}
	order := orderOf(job)
	order.Manifest = manifest
	return order, nil
}

func (u *updater) Orders(
	ctx context.Context,
	job downloadjob.Job,
) ([]domainRuntime.RunOrder, error) {
	current, err := u.arrow.Get(ctx, job.Namespace)
	if err != nil {
		return nil, fmt.Errorf("update: get current: %w", err)
	}
	own, err := u.orderAt(ctx, job)
	if err != nil {
		return nil, err
	}
	gained := u.graph.DiffDeps(current, own.Manifest).Added
	declared := make([]domain.Namespace, 0, len(gained))
	for _, edge := range gained {
		declared = append(declared, edge.Namespace)
	}
	orders, err := u.deps.OrdersOf(ctx, job, declared)
	if err != nil {
		return nil, fmt.Errorf("update: %w", err)
	}
	return append(orders, own), nil
}

func (u *updater) Judge(
	ctx context.Context,
	job downloadjob.Job,
) (target domain.Available, moved bool, err error) {
	unmoved, err := u.arrow.TargetUnmoved(ctx, job.Namespace, job.Target)
	if err != nil {
		return domain.Available{}, false, fmt.Errorf("update: is %s still the same: %w", job.Target.Ref, err)
	}
	if unmoved {
		return job.Target, false, nil
	}
	available, err := u.arrow.CheckAvailable(ctx, job.Namespace)
	if err != nil {
		return domain.Available{}, false, fmt.Errorf("update: %w", err)
	}
	if available == nil {
		return domain.Available{}, false, fmt.Errorf("update: %w", apperrors.ErrReleaseMoved)
	}
	return *available, available.Commit != job.Target.Commit, nil
}

func (u *updater) Refresh(
	context.Context,
	downloadjob.Job,
) error {
	return nil
}
