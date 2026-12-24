package deps

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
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
	diff := d.plans.DiffDeps(current, target)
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
	_, err = d.plans.Resolve(ctx, job.Namespace)
	if errors.Is(err, deptree.ErrCyclicDependency) {
		return fmt.Errorf("sync deps: %w: %w", apperrors.ErrInvalidManifest, err)
	}

	for _, declared := range added {
		if err := d.installOneDep(ctx, job, identities[declared]); err != nil {
			return err
		}
	}
	for _, declared := range rt.PendingDepSync.RemovedDeps {
		d.LetGo(ctx, declared, byNobodyElse)
	}
	return nil
}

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

func (d *deps) LetGo(
	ctx context.Context,
	declared domain.Namespace,
	isNamed func(
		ctx context.Context,
	) (bool, error),
) {
	depNs, err := d.arrow.ResolveCatalogued(ctx, declared)
	if err != nil {
		return
	}
	isDropped := func(ctx context.Context) (bool, error) { return d.isDropped(ctx, depNs, isNamed) }
	dropped, err := isDropped(ctx)
	if err != nil || !dropped {
		return
	}
	state, err := d.runtime.GetState(ctx, depNs)
	if err != nil || needsInstall(state) {
		return
	}
	if err := d.retire(ctx, depNs, state, isDropped); err != nil {
		slog.InfoContext(ctx, "retire a dependency nobody names any more", "ns", depNs, "err", err)
	}
}

func (d *deps) isDropped(
	ctx context.Context,
	ns domain.Namespace,
	isNamed func(
		ctx context.Context,
	) (bool, error),
) (bool, error) {
	arrow, err := d.arrow.Get(ctx, ns)
	if err != nil || arrow == nil {
		return false, err
	}
	wanted, err := d.isWanted(ctx, ns, *arrow)
	if err != nil || wanted {
		return false, err
	}
	named, err := d.needs.HasDependents(ctx, ns, "")
	if err == nil && !named {
		named, err = isNamed(ctx)
	}
	return err == nil && !named, err
}

func byNobodyElse(
	context.Context,
) (bool, error) {
	return false, nil
}

func edgesToNs(
	edges []domain.DependencyEdge,
) []domain.Namespace {
	ns := make([]domain.Namespace, 0, len(edges))
	for _, e := range edges {
		ns = append(ns, e.Identity())
	}
	return ns
}
