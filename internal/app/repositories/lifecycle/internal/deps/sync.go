package deps

import (
	"context"
	"errors"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

func (d *deps) SyncTargetDeps(
	ctx context.Context,
	job downloadjob.Job,
	current *domain.Arrow,
	target *domain.Arrow,
) error {
	rt, err := d.runtime.GetRuntime(ctx, job.Namespace)
	if err != nil {
		return fmt.Errorf("sync deps: %w", err)
	}
	added, dropped := changeOf(d.graph, rt.PendingDeps(), current, target)
	if len(added) == 0 && len(dropped) == 0 {
		return nil
	}
	if err := d.runtime.MarkOutdated(ctx, job.Namespace, added, dropped); err != nil {
		return fmt.Errorf("mark outdated: %w", err)
	}
	return d.installAdded(ctx, job, added)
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

func (d *deps) installAdded(
	ctx context.Context,
	job downloadjob.Job,
	added []domain.Namespace,
) error {
	if len(added) == 0 {
		return nil
	}
	identities, err := d.ensureAddedDeps(ctx, job.Namespace, added)
	if err != nil {
		return err
	}
	_, err = d.graph.Resolve(ctx, job.Namespace)
	if errors.Is(err, deptree.ErrCyclicDependency) {
		return fmt.Errorf("sync deps: %w: %w", apperrors.ErrInvalidManifest, err)
	}
	if err != nil {
		return fmt.Errorf("sync deps: %w", err)
	}
	for _, name := range added {
		if err := d.installWithOwnDeps(ctx, job, identities[name]); err != nil {
			return fmt.Errorf("sync deps: %w", err)
		}
	}
	return nil
}

func (d *deps) installWithOwnDeps(
	ctx context.Context,
	job downloadjob.Job,
	ns domain.Namespace,
) error {
	needed, err := stateNeedsInstall(ctx, d.runtime, ns)
	if err != nil {
		return fmt.Errorf("%s: %w", ns, err)
	}
	if !needed {
		return nil
	}
	plan, err := d.graph.Resolve(ctx, ns)
	if err != nil {
		return fmt.Errorf("resolve deps of %s: %w", ns, err)
	}
	if err := d.installPlan(ctx, job, plan); err != nil {
		return err
	}
	return d.installOneDep(ctx, job, ns)
}

func (d *deps) ensureAddedDeps(
	ctx context.Context,
	ns domain.Namespace,
	added []domain.Namespace,
) (map[domain.Namespace]domain.Namespace, error) {
	identities := make(map[domain.Namespace]domain.Namespace, len(added))
	for _, name := range added {
		identity, err := d.ensureDependency(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("sync deps: %w", err)
		}
		if identity == ns {
			return nil, fmt.Errorf("sync deps: %s depends on itself: %w", ns, apperrors.ErrInvalidManifest)
		}
		identities[name] = identity
	}
	return identities, nil
}
