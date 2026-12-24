package deps

import (
	"context"
	"errors"
	"fmt"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

func (d *deps) SyncTargetDeps(
	ctx context.Context,
	job downloadjob.Job,
	current *domain.Arrow,
	target *domain.Arrow,
) error {
	diff := d.graph.DiffDeps(current, target)
	if len(diff.Added) > 0 || len(diff.Removed) > 0 {
		if err := d.runtime.MarkOutdated(ctx, job.Namespace, edgesToNs(diff.Added), edgesToNs(diff.Removed)); err != nil {
			return fmt.Errorf("mark outdated: %w", err)
		}
	}

	state, err := d.runtime.GetState(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if state != domain.ArrowStateOutdated {
		return nil
	}
	return d.syncDeps(ctx, job)
}

func (d *deps) syncDeps(
	ctx context.Context,
	job downloadjob.Job,
) error {
	rt, err := d.runtime.GetRuntime(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("sync deps: %w", err)
	}
	if rt == nil || rt.State != domain.ArrowStateOutdated {
		return fmt.Errorf("sync deps: %w", apperrors.ErrStateViolation)
	}
	if rt.PendingDepSync == nil {
		return nil
	}

	added := rt.PendingDepSync.AddedDeps
	identities, err := d.ensureAddedDeps(ctx, job.Namespace, added)
	if err != nil {
		return err
	}
	plan, err := d.graph.Resolve(ctx, job.Namespace)
	if errors.Is(err, deptree.ErrCyclicDependency) {
		return fmt.Errorf("sync deps: %w: %w", apperrors.ErrInvalidManifest, err)
	}

	for _, declared := range added {
		if err := d.installOneDep(ctx, job, identities[declared]); err != nil {
			return err
		}
	}
	if err := d.startAddedServices(ctx, plan, identities); err != nil {
		return err
	}
	for _, declared := range rt.PendingDepSync.RemovedDeps {
		d.retireRemovedDep(ctx, declared)
	}
	return nil
}

func (d *deps) startAddedServices(
	ctx context.Context,
	plan models.Plan,
	identities map[domain.Namespace]domain.Namespace,
) error {
	for _, entry := range plan {
		identity, added := identities[entry.Namespace]
		if !added || entry.Type != domain.ServiceDep {
			continue
		}
		if err := d.startServiceDep(ctx, identity); err != nil {
			return fmt.Errorf("sync deps: start service dep %s: %w", entry.Namespace, err)
		}
	}
	return nil
}

// ensureAddedDeps catalogues the dependencies a row gained and returns the
// identity each declaration installs. A row that gained itself is refused.
func (d *deps) ensureAddedDeps(
	ctx context.Context,
	ns domain.Namespace,
	added []domain.Namespace,
) (map[domain.Namespace]domain.Namespace, error) {
	identities := make(map[domain.Namespace]domain.Namespace, len(added))
	for _, depNs := range added {
		identity, err := d.ensureDependency(ctx, depNs)
		if err != nil {
			return nil, fmt.Errorf("sync deps: %w", err)
		}
		if identity == ns {
			return nil, fmt.Errorf("sync deps: %s depends on itself: %w", ns, apperrors.ErrInvalidManifest)
		}
		identities[depNs] = identity
	}
	return identities, nil
}

// retireRemovedDep uninstalls, or stops, a dependency a row no longer
// declares once nothing else needs it. The declaration is mapped onto the
// row the catalog holds it under, since it may spell a commit in another case.
func (d *deps) retireRemovedDep(
	ctx context.Context,
	declared domain.Namespace,
) {
	depNs, err := d.arrow.ResolveCatalogued(ctx, declared)
	if err != nil {
		return
	}
	arrow, getErr := d.arrow.Get(ctx, depNs)
	if getErr != nil || arrow == nil || arrow.UserInstalled {
		return
	}
	hasDeps, depsErr := d.graph.HasDependents(ctx, depNs, "")
	if depsErr != nil || hasDeps {
		return
	}
	depState, stateErr := d.runtime.GetState(ctx, depNs)
	if stateErr != nil {
		return
	}
	switch depState {
	case domain.ArrowStateReady, domain.ArrowStateOutdated:
		_ = d.runtime.BeginUninstall(ctx, depNs, nil)
	case domain.ArrowStateRunning, domain.ArrowStateStopping:
		_ = d.runtime.BeginStop(ctx, depNs)
	case domain.ArrowStateAbsent,
		domain.ArrowStateInstalling,
		domain.ArrowStateUpdating,
		domain.ArrowStateDraining,
		domain.ArrowStateDetached,
		domain.ArrowStateUninstalling,
		domain.ArrowStateRemoved:
	}
}

func edgesToNs(edges []domain.DependencyEdge) []domain.Namespace {
	ns := make([]domain.Namespace, 0, len(edges))
	for _, e := range edges {
		ns = append(ns, e.Namespace)
	}
	return ns
}
