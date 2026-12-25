package rowremoval

import (
	"context"
	"errors"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	arrowrepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	runtimerepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/core/turn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type RowRemoval interface {
	Remove(
		ctx context.Context,
		ns domain.Namespace,
	) error
}

type rowRemoval struct {
	arrow     arrowrepo.Arrow
	graph     graph.Graph
	runtime   runtimerepo.Runtime
	lifecycle lifecycle.Lifecycle
	turns     turn.Turn[domain.Namespace]
}

func New(
	arrow arrowrepo.Arrow,
	graph graph.Graph,
	runtime runtimerepo.Runtime,
	lifecycle lifecycle.Lifecycle,
) RowRemoval {
	return &rowRemoval{arrow: arrow, graph: graph, runtime: runtime, lifecycle: lifecycle, turns: turn.New[domain.Namespace]()}
}

func (r *rowRemoval) Remove(
	ctx context.Context,
	ns domain.Namespace,
) error {
	ns, err := r.arrow.ResolveCatalogued(ctx, ns)
	if err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	done, err := r.turns.Take(ctx, ns.BareNamespace())
	if err != nil {
		return fmt.Errorf("remove %s: %w", ns, err)
	}
	defer done()
	return r.removeInTurn(ctx, ns)
}

func (r *rowRemoval) removeInTurn(
	ctx context.Context,
	ns domain.Namespace,
) error {
	extensions, err := r.relativesOf(ctx, ns)
	if err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	gone := r.requireGone(ctx, ns)
	if gone != nil && !errors.Is(gone, apperrors.ErrStateUnreadable) {
		return fmt.Errorf("remove: %w", gone)
	}
	if err := r.requireExtensionsGone(ctx, extensions.concerned); err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	family := append(slices.Clone(extensions.going), ns)
	needless := family
	if gone != nil {
		needless = extensions.going
	}
	if err := r.requireNoneNeeded(ctx, needless, family); err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	return r.removeRows(ctx, ns, extensions)
}

func (r *rowRemoval) relativesOf(
	ctx context.Context,
	parent domain.Namespace,
) (relatives, error) {
	linked, err := r.graph.ExtensionsOf(ctx, parent)
	if err != nil {
		return relatives{}, fmt.Errorf("what is linked to %s: %w", parent, err)
	}
	library, err := r.arrow.List(ctx, nil)
	if err != nil {
		return relatives{}, fmt.Errorf("what extends %s: %w", parent, err)
	}
	return relativesOf(parent, linked, models.VersionsOf(library)), nil
}

func (r *rowRemoval) requireNoneNeeded(
	ctx context.Context,
	rows []domain.Namespace,
	family []domain.Namespace,
) error {
	for _, row := range rows {
		if err := r.requireUnneeded(ctx, row, family); err != nil {
			return err
		}
	}
	return nil
}

func (r *rowRemoval) requireGone(
	ctx context.Context,
	ns domain.Namespace,
) error {
	state, err := r.settledState(ctx, ns)
	if err != nil {
		return err
	}
	if state.IsActive() {
		return apperrors.ErrStateViolation
	}
	rt, err := r.requireEnded(ctx, ns)
	if err != nil {
		return err
	}
	return requireUninstalled(ns, state, rt)
}

func (r *rowRemoval) settledState(
	ctx context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	unsettled := r.runtime.Settle(ctx, ns)
	state, err := r.runtime.GetState(ctx, ns)
	if err != nil {
		return "", fmt.Errorf("get state of %s: %w", ns, err)
	}
	if unsettled != nil {
		return "", fmt.Errorf("settle what the last run of %s left: %w", ns, unsettled)
	}
	return state, nil
}

func (r *rowRemoval) requireEnded(
	ctx context.Context,
	ns domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	rt, err := r.runtime.GetRuntime(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("get runtime of %s: %w", ns, err)
	}
	if rt != nil && rt.SideRun != nil {
		return nil, apperrors.NewMethodRunning(rt.SideRun.Method)
	}
	return rt, r.runtime.RequireEnded(ctx, ns)
}

func requireUninstalled(
	ns domain.Namespace,
	state domain.ArrowState,
	rt *domainRuntime.ArrowRuntime,
) error {
	if !state.IsInstalled() {
		return nil
	}
	if state.CanBegin(domain.MethodUninstall) && uninstallFailed(rt) {
		return nil
	}
	return apperrors.NewAffectedArrows(apperrors.ErrArrowInstalled, []domain.Namespace{ns})
}

func uninstallFailed(
	rt *domainRuntime.ArrowRuntime,
) bool {
	return rt != nil && rt.LastReturn != nil &&
		rt.LastReturn.Method == domain.MethodUninstall && !rt.LastReturn.Succeeded()
}

func (r *rowRemoval) requireExtensionsGone(
	ctx context.Context,
	extensions []domain.Namespace,
) error {
	installed := make([]domain.Namespace, 0, len(extensions))
	for _, extension := range extensions {
		state, err := r.settledState(ctx, extension)
		if err != nil {
			return err
		}
		isGone := !state.IsInstalled() && !state.IsActive()
		if isGone {
			continue
		}
		installed = append(installed, extension)
	}
	if len(installed) > 0 {
		return apperrors.NewAffectedArrows(apperrors.ErrArrowInstalled, installed)
	}
	return r.requireAllEnded(ctx, extensions)
}

func (r *rowRemoval) requireAllEnded(
	ctx context.Context,
	extensions []domain.Namespace,
) error {
	for _, extension := range extensions {
		if _, err := r.requireEnded(ctx, extension); err != nil {
			return err
		}
	}
	return nil
}

func (r *rowRemoval) requireUnneeded(
	ctx context.Context,
	row domain.Namespace,
	family []domain.Namespace,
) error {
	needed, err := r.graph.HasDependents(ctx, row, "")
	if err != nil {
		return fmt.Errorf("check dependents: %w", err)
	}
	if !needed {
		return nil
	}
	dependents, err := r.graph.GetDependents(ctx, row)
	if err != nil {
		return fmt.Errorf("name dependents: %w", err)
	}
	goesToo := func(dependent domain.Namespace) bool { return slices.Contains(family, dependent) }
	others := slices.DeleteFunc(slices.Clone(dependents), goesToo)
	if len(dependents) > 0 && len(others) == 0 {
		return nil
	}
	return apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, others)
}

func (r *rowRemoval) removeRows(
	ctx context.Context,
	ns domain.Namespace,
	extensions relatives,
) error {
	for _, row := range append(slices.Clone(extensions.going), ns) {
		if err := r.lifecycle.Withdraw(ctx, row); err != nil {
			return fmt.Errorf("remove %s: %w", row, err)
		}
	}
	for _, extension := range extensions.staying() {
		if err := r.graph.UnlinkExtension(ctx, extension); err != nil {
			return fmt.Errorf("remove %s: %w", ns, err)
		}
	}
	for _, extension := range extensions.going {
		err := r.arrow.Remove(ctx, extension)
		if err != nil && !errors.Is(err, apperrors.ErrNotFound) {
			return fmt.Errorf("remove %s: %w", extension, err)
		}
	}
	if err := r.arrow.Remove(ctx, ns); err != nil {
		return fmt.Errorf("remove %s: %w", ns, err)
	}
	return nil
}
