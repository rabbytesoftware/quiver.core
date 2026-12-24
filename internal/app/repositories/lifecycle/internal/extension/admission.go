package extension

import (
	"context"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
)

type admission struct {
	arrow    Arrow
	runtime  Runtime
	graph    Graph
	platform domain.OS
}

func (a *admission) JoinParent(
	ctx context.Context,
	ns domain.Namespace,
) error {
	row, err := a.arrow.Get(ctx, ns)
	if err != nil {
		return fmt.Errorf("read %s: %w", ns, err)
	}
	if row.Extends == nil {
		return a.graph.UnlinkExtension(ctx, ns)
	}
	parent, err := a.parentFor(ctx, ns, *row)
	if err != nil {
		return err
	}
	if err := a.graph.LinkExtension(ctx, ns, parent); err != nil {
		return err
	}
	if err := a.arrow.MarkUserInstalled(ctx, parent); err != nil {
		return fmt.Errorf("mark %s as wanted: %w", parent, err)
	}
	return nil
}

func (a *admission) parentFor(
	ctx context.Context,
	ns domain.Namespace,
	extension domain.Arrow,
) (domain.Namespace, error) {
	installed, err := a.installedParents(ctx, extension.Extends.Arrow)
	if err != nil {
		return "", err
	}
	if len(installed) == 0 {
		return "", apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, []domain.Namespace{extension.Extends.Arrow})
	}
	fitting := slices.IndexFunc(installed, func(parent domain.Arrow) bool {
		return len(extensionfit.ExtensionFit(parent, extension, a.platform)) == 0
	})
	if fitting < 0 {
		return "", apperrors.NewExtensionNotAccepted(ns, extensionfit.ExtensionFit(installed[0], extension, a.platform))
	}
	return installed[fitting].Namespace, nil
}

func (a *admission) installedParents(
	ctx context.Context,
	bare domain.Namespace,
) ([]domain.Arrow, error) {
	views, err := a.arrow.List(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("list the versions of %s: %w", bare, err)
	}
	position := slices.IndexFunc(views, func(view models.ArrowView) bool { return view.Namespace == bare })
	if position < 0 {
		return nil, nil
	}
	parents := []domain.Arrow{}
	for _, version := range views[position].Versions {
		found, err := a.installedRow(ctx, version.Namespace)
		if err != nil {
			return nil, err
		}
		parents = append(parents, found...)
	}
	slices.SortStableFunc(parents, lastUsedFirst)
	return parents, nil
}

func lastUsedFirst(
	one domain.Arrow,
	other domain.Arrow,
) int {
	return other.LastUsedAt.Compare(one.LastUsedAt)
}

func (a *admission) installedRow(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	return a.rowIf(ctx, ns, isUsable)
}

func isUsable(
	state domain.ArrowState,
) bool {
	return state.IsInstalled() && state != domain.ArrowStateUninstalling
}

func isUsableSoon(
	state domain.ArrowState,
) bool {
	return isUsable(state) || state == domain.ArrowStateInstalling
}

func (a *admission) rowIf(
	ctx context.Context,
	ns domain.Namespace,
	wanted func(state domain.ArrowState) bool,
) ([]domain.Arrow, error) {
	state, err := a.runtime.GetState(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("get state of %s: %w", ns, err)
	}
	if !wanted(state) {
		return nil, nil
	}
	row, err := a.arrow.Get(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", ns, err)
	}
	installed := *row
	installed.Namespace = ns
	return []domain.Arrow{installed}, nil
}

func (a *admission) RequireNoneStranded(
	ctx context.Context,
	parent domain.Namespace,
	target *domain.Arrow,
) error {
	linked, err := a.graph.ExtensionsOf(ctx, parent)
	if err != nil {
		return err
	}
	next := *target
	next.Namespace = parent
	stranded := &StrandedError{}
	for _, extension := range linked {
		problems, err := a.problemsWith(ctx, next, extension)
		if err != nil {
			return err
		}
		stranded = stranded.with(extension, problems)
	}
	if len(stranded.extensions) > 0 {
		return stranded
	}
	return nil
}

func (a *admission) problemsWith(
	ctx context.Context,
	parent domain.Arrow,
	extension domain.Namespace,
) ([]extensionfit.Problem, error) {
	installed, err := a.rowIf(ctx, extension, isUsableSoon)
	if err != nil || len(installed) == 0 {
		return nil, err
	}
	return extensionfit.ExtensionFit(parent, installed[0], a.platform), nil
}
