package deps

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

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
	added, removed := changedNeeds(d.graph.DiffDeps(current, target))
	if len(added) > 0 || len(removed) > 0 {
		if err := d.runtime.MarkOutdated(ctx, ns, added, removed); err != nil {
			return fmt.Errorf("mark outdated: %w", err)
		}
	}

	state, err := d.runtime.GetState(ctx, ns)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if state != domain.ArrowStateOutdated {
		return nil
	}
	return d.syncDeps(ctx, ns)
}

func (d *deps) syncDeps(
	ctx context.Context,
	ns domain.Namespace,
) error {
	rt, err := d.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return fmt.Errorf("sync deps: %w", err)
	}
	if rt == nil || rt.State != domain.ArrowStateOutdated {
		return fmt.Errorf("sync deps: %w", apperrors.ErrStateViolation)
	}

	syncInfo := rt.PendingDepSync
	if syncInfo == nil {
		return nil
	}

	identities, err := d.ensureAddedDeps(ctx, ns, syncInfo.AddedDeps)
	if err != nil {
		return err
	}
	_, err = d.graph.Resolve(ctx, ns)
	if errors.Is(err, deptree.ErrCyclicDependency) {
		return fmt.Errorf("sync deps: %w: %w", apperrors.ErrInvalidManifest, err)
	}

	for _, depNs := range syncInfo.AddedDeps {
		err := d.installDeps(ctx, identities[depNs])
		if err == nil {
			err = d.installOneDep(ctx, identities[depNs])
		}
		if err != nil {
			return fmt.Errorf("sync deps: %w", apperrors.NewAffectedArrows(err, []domain.Namespace{identities[depNs]}))
		}
	}

	d.removed.Store(ns, syncInfo.RemovedDeps)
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
			return nil, fmt.Errorf("sync deps: %w", apperrors.NewAffectedArrows(err, []domain.Namespace{depNs}))
		}
		if identity == ns {
			return nil, fmt.Errorf("sync deps: %s depends on itself: %w", ns, apperrors.ErrInvalidManifest)
		}
		identities[depNs] = identity
	}
	return identities, nil
}

func (d *deps) updateEndedOf(
	ctx context.Context,
	rt domainRuntime.ArrowRuntime,
) {
	stored, _ := d.removed.LoadAndDelete(rt.Ref)
	removed, _ := stored.([]domain.Namespace)
	d.updateEnded(ctx, rt, func(ctx context.Context) { d.retireAll(ctx, removed) })
}

func (d *deps) retireAll(
	ctx context.Context,
	removed []domain.Namespace,
) {
	for _, declared := range removed {
		if err := d.retireRemovedDep(ctx, declared); err != nil {
			slog.WarnContext(ctx, "update: retire what is no longer needed", "need", declared, "err", err)
		}
	}
}

func (d *deps) retireRemovedDep(
	ctx context.Context,
	declared domain.Namespace,
) error {
	row, err := d.arrow.ResolveCatalogued(ctx, declared)
	if err != nil {
		return fmt.Errorf("find its row: %w", err)
	}
	arrow, err := d.arrow.Get(ctx, row)
	if err != nil {
		return fmt.Errorf("read %s: %w", row, err)
	}
	isNeeded, err := d.isNeeded(ctx, row)
	if err != nil || isNeeded || arrow.UserInstalled {
		return err
	}
	if err := d.StopIfRunning(ctx, row); err != nil {
		return err
	}
	return d.runtime.BeginUninstall(ctx, row, nil)
}

func (d *deps) isNeeded(
	ctx context.Context,
	row domain.Namespace,
) (bool, error) {
	naming, err := d.graph.DependentsNaming(ctx, row)
	takingAny, bareErr := d.graph.DependentsNaming(ctx, row.BareNamespace())
	return len(naming)+len(takingAny) > 0, errors.Join(err, bareErr)
}

func changedNeeds(
	diff models.DepDiff,
) (added, removed []domain.Namespace) {
	added, removed = edgesToNs(diff.Added), edgesToNs(diff.Removed)
	for _, need := range diff.Constrained {
		added = append(added, need.Namespace.WithRef(need.NewConstraint))
		removed = append(removed, need.Namespace.WithRef(need.OldConstraint))
	}
	return added, removed
}

func edgesToNs(edges []domain.DependencyEdge) []domain.Namespace {
	ns := make([]domain.Namespace, 0, len(edges))
	for _, e := range edges {
		ns = append(ns, e.Namespace)
	}
	return ns
}
