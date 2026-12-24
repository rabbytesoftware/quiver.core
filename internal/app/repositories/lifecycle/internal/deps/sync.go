package deps

import (
	"context"
	"errors"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

func (d *deps) SyncTargetDeps(
	ctx context.Context,
	ns domain.Namespace,
	current *domain.Arrow,
	target *domain.Arrow,
) error {
	rt, err := d.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("sync deps: %w", err)
	}
	change := d.changeOf(pendingOf(rt), current, target)
	if len(change.Added) == 0 && len(change.Retired) == 0 {
		return nil
	}
	if err := d.runtime.MarkOutdated(ctx, ns, change.Added, change.Retired); err != nil {
		return fmt.Errorf("mark outdated: %w", err)
	}
	return d.installAdded(ctx, ns, change.Added)
}

func pendingOf(
	rt *domainRuntime.ArrowRuntime,
) domainRuntime.DepSyncInfo {
	if rt == nil || rt.PendingDepSync == nil {
		return domainRuntime.DepSyncInfo{}
	}
	return *rt.PendingDepSync
}

func (d *deps) changeOf(
	pending domainRuntime.DepSyncInfo,
	current *domain.Arrow,
	target *domain.Arrow,
) TargetChange {
	diff := d.graph.DiffDeps(current, target)
	declared := d.graph.Declared(target)
	isDropped := func(name domain.Namespace) bool { return !slices.Contains(declared, name) }
	isDeclared := func(name domain.Namespace) bool { return slices.Contains(declared, name) }
	return TargetChange{
		Added:   slices.DeleteFunc(joined(pending.AddedDeps, diff.Added), isDropped),
		Retired: slices.DeleteFunc(joined(pending.AddedDeps, pending.RemovedDeps, pending.LeftDeps, diff.Removed), isDeclared),
	}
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
	ns domain.Namespace,
	added []domain.Namespace,
) error {
	if len(added) == 0 {
		return nil
	}
	identities, err := d.ensureAddedDeps(ctx, ns, added)
	if err != nil {
		return err
	}
	plan, err := d.graph.Resolve(ctx, ns)
	if errors.Is(err, deptree.ErrCyclicDependency) {
		return fmt.Errorf("sync deps: %w: %w", apperrors.ErrInvalidManifest, err)
	}
	if err != nil {
		return fmt.Errorf("sync deps: %w", err)
	}
	for _, name := range added {
		if err := d.installWithOwnDeps(ctx, identities[name]); err != nil {
			return fmt.Errorf("sync deps: %w", err)
		}
	}
	return d.startAdded(ctx, plan, identities)
}

func (d *deps) installWithOwnDeps(
	ctx context.Context,
	ns domain.Namespace,
) error {
	state, err := d.runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("get state of %s: %w", ns, err)
	}
	if !needsInstall(state) {
		return nil
	}
	if err := d.installDeps(ctx, ns); err != nil {
		return err
	}
	return d.installOneDep(ctx, ns)
}

func (d *deps) startAdded(
	ctx context.Context,
	plan models.Plan,
	identities map[domain.Namespace]domain.Namespace,
) error {
	for _, entry := range plan {
		identity, isAdded := identities[entry.Namespace]
		if !isAdded || entry.Type != domain.ServiceDep {
			continue
		}
		if err := d.startServiceDep(ctx, identity); err != nil {
			return fmt.Errorf("sync deps: %w", err)
		}
	}
	return nil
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
