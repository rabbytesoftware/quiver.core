package deps

import (
	"context"
	"errors"
	"fmt"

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
	return nil
}

func orderFor(
	job downloadjob.Job,
	ns domain.Namespace,
	vars map[string]string,
) domainRuntime.RunOrder {
	return domainRuntime.RunOrder{
		Namespace: ns,
		Method:    domain.MethodInstall,
		Variables: vars,
		JobID:     job.ID,
		Holding:   job.Holding,
	}
}

func needsInstall(
	state domain.ArrowState,
) bool {
	return state == "" ||
		state == domain.ArrowStateAbsent ||
		state == domain.ArrowStateInstalling ||
		state == domain.ArrowStateRemoved
}

func (d *deps) installPlan(
	ctx context.Context,
	job downloadjob.Job,
	plan models.Plan,
) error {
	identities := make(map[domain.Namespace]domain.Namespace, len(plan))
	for _, entry := range plan {
		identity, err := d.ensureDependency(ctx, entry.Namespace)
		if err != nil {
			return err
		}
		identities[entry.Namespace] = identity
	}
	for _, entry := range plan {
		if err := d.installPlanned(ctx, job, identities[entry.Namespace], entry.Type); err != nil {
			return err
		}
	}
	return nil
}

func (d *deps) installPlanned(
	ctx context.Context,
	job downloadjob.Job,
	depNs domain.Namespace,
	kind domain.DepType,
) error {
	if err := d.installOneDep(ctx, job, depNs); err != nil {
		return err
	}
	if kind != domain.ServiceDep {
		return nil
	}
	return d.startServiceDep(ctx, depNs)
}

// ensureDependency returns the catalogued row a dependency declaration
// installs, adding it when missing. A declaration with a selector is its own
// identity; a bare one is decided when it is first added.
func (d *deps) ensureDependency(
	ctx context.Context,
	declared domain.Namespace,
) (domain.Namespace, error) {
	catalogued, err := d.isCatalogued(ctx, declared)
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
	if err == nil || ctx.Err() != nil {
		return err
	}
	failed := apperrors.NewAffectedArrows(apperrors.ErrDependencyFailed, []domain.Namespace{depNs})
	return fmt.Errorf("%w: %w", failed, err)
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
	needed, err := d.stateNeedsInstall(ctx, order.Namespace)
	if err != nil || !needed {
		return false, err
	}

	closeBracket, err := d.brackets.Open(ctx, order.Namespace)
	if err != nil {
		return false, err
	}
	defer closeBracket()
	needed, err = d.stateNeedsInstall(ctx, order.Namespace)
	if err != nil || !needed {
		return false, err
	}
	return true, d.runtime.BeginInstall(ctx, order)
}

func (d *deps) stateNeedsInstall(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	state, err := d.runtime.GetState(ctx, ns)
	if err != nil {
		return false, fmt.Errorf("get state: %w", err)
	}
	return needsInstall(state), nil
}

func (d *deps) startServiceDep(ctx context.Context, depNs domain.Namespace) error {
	state, err := d.runtime.GetState(ctx, depNs)
	if err != nil {
		return fmt.Errorf("start service dep %s: get state: %w", depNs, err)
	}
	if state == domain.ArrowStateRunning {
		return nil
	}

	if beErr := d.runtime.BeginExecution(ctx, depNs, domain.MethodExecute, nil); beErr != nil {
		if !errors.Is(beErr, apperrors.ErrStateViolation) {
			return fmt.Errorf("start service dep %s: %w", depNs, beErr)
		}
	}
	return nil
}

// isCatalogued reports whether declared is already a row; a bare
// declaration never is, since no row is keyed without a selector.
func (d *deps) isCatalogued(
	ctx context.Context,
	declared domain.Namespace,
) (bool, error) {
	if declared.Ref() == "" {
		return false, nil
	}
	exists, err := d.arrow.Exists(ctx, declared)
	if err != nil {
		return false, fmt.Errorf("check dep %s: %w", declared, err)
	}
	return exists, nil
}
