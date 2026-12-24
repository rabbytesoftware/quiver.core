package deps

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (d *deps) CarryOut(
	ctx context.Context,
	job downloadjob.Job,
) error {
	plan, err := d.graph.Resolve(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("install: resolve deps: %w", err)
	}
	if err := d.installPlan(ctx, job, plan); err != nil {
		return fmt.Errorf("install: %w", err)
	}
	if err := d.installAwaited(ctx, orderFor(job, job.Namespace, job.Variables)); err != nil {
		return fmt.Errorf("install: %w", err)
	}
	if err := d.extensions.MarkParent(ctx, job.Namespace); err != nil {
		slog.WarnContext(ctx, "install: the parent of an extension isn't marked as wanted", "ns", job.Namespace, "err", err)
	}
	return nil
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
	err := d.installAwaited(ctx, orderFor(job, depNs, nil))
	if err == nil || ctx.Err() != nil || isRefusedByParent(err) {
		return err
	}
	failed := apperrors.NewAffectedArrows(apperrors.ErrDependencyFailed, []domain.Namespace{depNs})
	return fmt.Errorf("%w: %w", failed, err)
}

func isRefusedByParent(
	err error,
) bool {
	return errors.Is(err, apperrors.ErrExtensionParentMissing) || errors.Is(err, apperrors.ErrExtensionNotAccepted)
}

func (d *deps) installAwaited(
	ctx context.Context,
	order domainRuntime.RunOrder,
) error {
	ended, stop, err := d.runtime.ListenEnded(ctx, order.Namespace)
	if err != nil {
		return fmt.Errorf("listen to %s: %w", order.Namespace, err)
	}
	defer stop()

	begun, err := d.beginInstall(ctx, order)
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
) (bool, error) {
	needed, err := stateNeedsInstall(ctx, d.runtime, order.Namespace)
	if err != nil || !needed {
		return false, err
	}

	closeBracket, err := d.brackets.Open(ctx, order.Namespace)
	if err != nil {
		return false, err
	}
	defer closeBracket()
	needed, err = stateNeedsInstall(ctx, d.runtime, order.Namespace)
	if err != nil || !needed {
		return false, err
	}
	return true, d.runtime.BeginInstall(ctx, order)
}
