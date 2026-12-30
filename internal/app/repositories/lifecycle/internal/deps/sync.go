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

	removed := d.cataloguedRows(ctx, syncInfo.RemovedDeps)
	identities, err := d.ensureAddedDeps(ctx, ns, syncInfo.AddedDeps)
	if err != nil {
		return err
	}
	_, err = d.graph.Resolve(ctx, ns)
	if errors.Is(err, deptree.ErrCyclicDependency) {
		return fmt.Errorf("sync deps: %w: %w", apperrors.ErrInvalidManifest, err)
	}

	for _, depNs := range syncInfo.AddedDeps {
		if err := d.installOneDep(ctx, identities[depNs]); err != nil {
			return fmt.Errorf("sync deps: %w", apperrors.NewAffectedArrows(err, []domain.Namespace{identities[depNs]}))
		}
	}

	d.removed.Store(ns, removed)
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
	d.updateEnded(ctx, rt, func(ctx context.Context) {
		for _, row := range removed {
			d.retireRemovedDep(ctx, row)
		}
	})
}

func (d *deps) retireRemovedDep(
	ctx context.Context,
	depNs domain.Namespace,
) {
	arrow, getErr := d.arrow.Get(ctx, depNs)
	if getErr != nil || arrow == nil || arrow.UserInstalled {
		return
	}
	isNeeded, err := d.isNeeded(ctx, depNs)
	if err != nil || isNeeded {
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

func (d *deps) cataloguedRows(
	ctx context.Context,
	needs []domain.Namespace,
) (rows []domain.Namespace) {
	for _, need := range needs {
		row, err := d.arrow.ResolveCatalogued(ctx, need)
		if err != nil {
			slog.WarnContext(ctx, "sync deps: find the row of a removed need", "need", need, "err", err)
			continue
		}
		rows = append(rows, row)
	}
	return rows
}

func (d *deps) isNeeded(
	ctx context.Context,
	row domain.Namespace,
) (bool, error) {
	naming, err := d.graph.DependentsNaming(ctx, row)
	if err != nil {
		return false, err
	}
	takingAny, err := d.graph.DependentsNaming(ctx, row.BareNamespace())
	return len(naming)+len(takingAny) > 0, err
}

func changedNeeds(
	diff models.DepDiff,
) (added []domain.Namespace, removed []domain.Namespace) {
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
