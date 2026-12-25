package deps

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps/internal/kin"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (d *deps) CarryOut(
	ctx context.Context,
	job downloadjob.Job,
) error {
	defer d.family.Dropping.HoldLook()()
	plan, err := d.plans.Resolve(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("install: resolve deps: %w", err)
	}
	if err := d.installPlan(ctx, job, plan); err != nil {
		return fmt.Errorf("install: %w", err)
	}
	if err := d.installOwn(ctx, job); err != nil {
		return fmt.Errorf("install: %w", err)
	}
	return nil
}

func (d *deps) installOwn(
	ctx context.Context,
	job downloadjob.Job,
) error {
	order := orderFor(job, job.Namespace, job.Variables)
	refused := d.installAwaited(ctx, order, d.family.Brackets.Open)
	if !errors.Is(refused, apperrors.ErrExtensionNotAccepted) && !errors.Is(refused, apperrors.ErrExtensionParentMissing) {
		return refused
	}
	if err := d.place(ctx, job.Namespace, job.Variables); err != nil {
		return err
	}
	return d.installAwaited(ctx, order, d.family.Brackets.Open)
}

func (d *deps) installPlan(
	ctx context.Context,
	job downloadjob.Job,
	plan models.Plan,
) error {
	identities := make([]domain.Namespace, len(plan))
	for i, entry := range plan {
		identity, err := d.ensureDependency(ctx, entry.Namespace)
		if err != nil {
			return err
		}
		identities[i] = identity
	}
	for _, identity := range identities {
		if err := d.installOneDep(ctx, job, identity); err != nil {
			return err
		}
	}
	return nil
}

func (d *deps) ensureDependency(
	ctx context.Context,
	declared domain.Namespace,
) (domain.Namespace, error) {
	catalogued, err := isCatalogued(ctx, d.arrow, declared)
	if err != nil {
		return "", err
	}
	if catalogued {
		return declared, nil
	}

	identity, err := d.arrow.AddDependency(ctx, declared)
	if err != nil {
		return "", fmt.Errorf("add dep %s: %w", declared, err)
	}
	return identity, nil
}

func (d *deps) installOneDep(
	ctx context.Context,
	job downloadjob.Job,
	depNs domain.Namespace,
) error {
	if err := d.awaitLeaving(ctx, depNs); err != nil {
		return err
	}
	err := d.installAwaited(ctx, orderFor(job, depNs, nil), d.openDependency)
	if err == nil || ctx.Err() != nil || isRefusedByParent(err) {
		return err
	}
	failed := apperrors.NewAffectedArrows(apperrors.ErrDependencyFailed, []domain.Namespace{depNs})
	return fmt.Errorf("%w: %w", failed, err)
}

func (d *deps) awaitLeaving(
	ctx context.Context,
	ns domain.Namespace,
) error {
	state, err := d.runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if state != domain.ArrowStateUninstalling {
		return nil
	}
	return d.family.Leaving.AwaitUninstalled(ctx, ns)
}

func isRefusedByParent(
	err error,
) bool {
	return errors.Is(err, apperrors.ErrExtensionParentMissing) || errors.Is(err, apperrors.ErrExtensionNotAccepted)
}

func (d *deps) installAwaited(
	ctx context.Context,
	order domainRuntime.RunOrder,
	open kin.OpenFn,
) error {
	err := d.installOnce(ctx, order, open)
	if errors.Is(err, apperrors.ErrInterrupted) {
		return d.installOnce(ctx, order, open)
	}
	return err
}

func (d *deps) installOnce(
	ctx context.Context,
	order domainRuntime.RunOrder,
	open kin.OpenFn,
) error {
	ended, stop, err := d.runtime.ListenEnded(ctx, order.Namespace)
	if err != nil {
		return fmt.Errorf("listen to %s: %w", order.Namespace, err)
	}
	defer stop()

	begun, err := d.beginInstall(ctx, order, open)
	if errors.Is(err, apperrors.ErrStateViolation) {
		return d.awaitOther(ctx, order.Namespace, ended, err)
	}
	if err != nil || !begun {
		return err
	}
	return d.awaitEnd(ctx, order.Namespace, order.JobID, ended)
}

func (d *deps) beginInstall(
	ctx context.Context,
	order domainRuntime.RunOrder,
	open kin.OpenFn,
) (bool, error) {
	needed, err := stateNeedsInstall(ctx, d.runtime, order.Namespace)
	if err != nil || !needed {
		return false, err
	}

	done, err := open(ctx, order.Namespace)
	if err != nil {
		return false, err
	}
	defer done()
	needed, err = stateNeedsInstall(ctx, d.runtime, order.Namespace)
	if err != nil || !needed {
		return false, err
	}
	return true, d.runtime.BeginInstall(ctx, order)
}
