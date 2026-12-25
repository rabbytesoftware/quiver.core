package retarget

import (
	"context"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (w *world) RunAwaited(
	ctx context.Context,
	order domainRuntime.RunOrder,
	begin func(
		ctx context.Context,
		order domainRuntime.RunOrder,
	) error,
) error {
	if err := begin(ctx, order); err != nil {
		return err
	}
	if w.outcome != domainRuntime.ExecutionOutcomeSuccess {
		return apperrors.ErrStepFailed
	}
	return nil
}

func (w *world) VersionDependents(
	context.Context,
	domain.Namespace,
) ([]domain.Namespace, error) {
	return w.needing, w.failing["dependents"]
}

func (w *world) OrdersOf(
	_ context.Context,
	job downloadjob.Job,
	declared []domain.Namespace,
) ([]domainRuntime.RunOrder, error) {
	orders := make([]domainRuntime.RunOrder, len(declared))
	for i, ns := range declared {
		orders[i] = domainRuntime.RunOrder{Namespace: ns, JobID: job.ID}
	}
	return orders, w.failing["orders"]
}

func (w *world) InstallAdded(
	_ context.Context,
	_ downloadjob.Job,
	added []domain.Namespace,
) error {
	w.installs = append(w.installs, added...)
	w.marked = append(w.marked, added...)
	return w.call("install added")
}

func (w *world) HasInstalledDependent(
	context.Context,
	domain.Namespace,
) (bool, error) {
	return w.isNeeded, w.failing["needed"]
}

func (w *world) TakeUnneeded(
	_ context.Context,
	ns domain.Namespace,
) {
	_ = w.call("take " + ns.Ref())
}
