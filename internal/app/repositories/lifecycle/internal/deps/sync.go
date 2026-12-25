package deps

import (
	"context"
	"fmt"
<<<<<<< HEAD
	"slices"
=======
>>>>>>> 0bde1c23

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (d *deps) SyncTargetDeps(
	ctx context.Context,
	job downloadjob.Job,
	current *domain.Arrow,
	target *domain.Arrow,
) error {
<<<<<<< HEAD
=======
	diff := d.plans.DiffDeps(current, target)
	gained, err := d.gainedBy(ctx, diff)
	if err != nil {
		return err
	}
	if len(gained)+len(diff.Lost()) > 0 {
		err = d.runtime.MarkOutdated(ctx, job.Namespace, gained, diff.Lost())
	}
	if err != nil {
		return fmt.Errorf("mark outdated: %w", err)
	}

	state, err := d.runtime.GetState(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if state != domain.ArrowStateOutdated {
		return nil
	}
	return d.syncDeps(ctx, job, target)
}

func (d *deps) syncDeps(
	ctx context.Context,
	job downloadjob.Job,
	target *domain.Arrow,
) error {
>>>>>>> 0bde1c23
	rt, err := d.runtime.GetRuntime(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("sync deps: %w", err)
	}
	added, dropped := changeOf(d.graph, rt.PendingDeps(), current, target)
	if len(added) == 0 && len(dropped) == 0 {
		return nil
	}
<<<<<<< HEAD
	if err := d.runtime.MarkOutdated(ctx, job.Namespace, added, dropped); err != nil {
		return fmt.Errorf("mark outdated: %w", err)
	}
	return d.InstallSynced(ctx, job, added)
}

func changeOf(
	graph Graph,
	pending domainRuntime.DepSyncInfo,
	current *domain.Arrow,
	target *domain.Arrow,
) (added, dropped []domain.Namespace) {
	diff := graph.DiffDeps(current, target)
	declared := graph.Declared(target)
	isDropped := func(name domain.Namespace) bool { return !slices.Contains(declared, name) }
	added = slices.DeleteFunc(joined(pending.AddedDeps, diff.Added), isDropped)
	return added, undeclared(joined(pending.AddedDeps, pending.RemovedDeps, pending.LeftDeps, diff.Removed), declared)
}

func undeclared(
	names []domain.Namespace,
	declared []domain.Namespace,
) []domain.Namespace {
	isDeclared := func(name domain.Namespace) bool { return slices.Contains(declared, name) }
	return slices.DeleteFunc(slices.Clone(names), isDeclared)
}

func joined(
	lists ...[]domain.Namespace,
) []domain.Namespace {
	names := slices.Concat(lists...)
	slices.Sort(names)
	return slices.Compact(names)
}
=======
	if _, err := d.family.Dropping.Mark(ctx, rt.PendingDepSync.RemovedDeps, *target); err != nil {
		return fmt.Errorf("sync deps: %w", err)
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
		if err := d.bring(ctx, job, identities[declared]); err != nil {
			return err
		}
	}
	return nil
}

func (d *deps) bring(
	ctx context.Context,
	job downloadjob.Job,
	ns domain.Namespace,
) error {
	if err := d.awaitLeaving(ctx, ns); err != nil {
		return err
	}
	isNew, err := stateNeedsInstall(ctx, d.runtime, ns)
	if err != nil {
		return err
	}
	if !isNew {
		return d.installOneDep(ctx, job, ns)
	}
	if _, err := d.family.Dropping.Mark(ctx, []domain.Namespace{ns}, domain.Arrow{}); err != nil {
		return fmt.Errorf("sync deps: %w", err)
	}
	return d.installOneDep(ctx, job, ns)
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
>>>>>>> 0bde1c23
