package extension

import (
	"context"
	"fmt"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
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
	installed, err := a.requireParents(ctx, row.Extends.Arrow)
	if err != nil {
		return err
	}
	if a.accepting(installed, *row) < 0 {
		return a.joinWithOlder(ctx, ns, installed, a.refusal(ns, installed, *row))
	}
	return a.join(ctx, ns, installed, *row)
}

func (a *admission) JoinWithOlder(
	ctx context.Context,
	ns domain.Namespace,
	refusal error,
) error {
	row, err := a.arrow.Get(ctx, ns)
	if err != nil {
		return fmt.Errorf("read %s: %w", ns, err)
	}
	if row.Extends == nil {
		return refusal
	}
	installed, err := a.requireParents(ctx, row.Extends.Arrow)
	if err != nil {
		return err
	}
	return a.joinWithOlder(ctx, ns, installed, refusal)
}

func (a *admission) joinWithOlder(
	ctx context.Context,
	ns domain.Namespace,
	installed []domain.Arrow,
	refusal error,
) error {
	read := []domain.Arrow{}
	found, err := a.arrow.AdvanceToAccepted(ctx, ns, func(extension domain.Arrow) bool {
		read = append(read, extension)
		return a.accepting(installed, extension) >= 0
	})
	if err != nil {
		return fmt.Errorf("look for an older release of %s: %w", ns, err)
	}
	if !found && len(read) > 0 {
		return a.refusal(ns, installed, read[0])
	}
	if !found {
		return refusal
	}
	row, err := a.arrow.Get(ctx, ns)
	if err != nil {
		return fmt.Errorf("read %s: %w", ns, err)
	}
	if a.accepting(installed, *row) < 0 {
		return refusal
	}
	return a.join(ctx, ns, installed, *row)
}

func (a *admission) refusal(
	ns domain.Namespace,
	installed []domain.Arrow,
	extension domain.Arrow,
) error {
	return apperrors.NewExtensionNotAccepted(ns, extensionfit.ClosestFit(installed, extension, a.platform))
}

func (a *admission) accepting(
	installed []domain.Arrow,
	extension domain.Arrow,
) int {
	return slices.IndexFunc(installed, func(parent domain.Arrow) bool {
		return len(extensionfit.ExtensionFit(parent, extension, a.platform)) == 0
	})
}

func (a *admission) join(
	ctx context.Context,
	ns domain.Namespace,
	installed []domain.Arrow,
	extension domain.Arrow,
) error {
	parent := installed[a.accepting(installed, extension)].Namespace
	if err := a.graph.LinkExtension(ctx, ns, parent); err != nil {
		return err
	}
	if err := a.arrow.MarkUserInstalled(ctx, parent); err != nil {
		return fmt.Errorf("mark %s as wanted: %w", parent, err)
	}
	return nil
}

func (a *admission) requireParents(
	ctx context.Context,
	bare domain.Namespace,
) ([]domain.Arrow, error) {
	installed, err := a.installedParents(ctx, bare)
	if err != nil {
		return nil, err
	}
	if len(installed) == 0 {
		return nil, apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, []domain.Namespace{bare})
	}
	return installed, nil
}

func (a *admission) installedParents(
	ctx context.Context,
	bare domain.Namespace,
) ([]domain.Arrow, error) {
	versions, err := a.arrow.ParentVersions(ctx, bare)
	if err != nil {
		return nil, fmt.Errorf("read the versions of %s: %w", bare, err)
	}
	parents := []domain.Arrow{}
	for _, version := range versions {
		state, err := a.stateOf(ctx, version.Namespace)
		if err != nil {
			return nil, err
		}
		if !isUsable(state) {
			continue
		}
		parents = append(parents, version)
	}
	slices.SortStableFunc(parents, lastUsedFirst)
	return parents, nil
}

func (a *admission) stateOf(
	ctx context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	state, err := a.runtime.GetState(ctx, ns)
	if err != nil {
		return "", fmt.Errorf("get state of %s: %w", ns, err)
	}
	return state, nil
}

func lastUsedFirst(
	one domain.Arrow,
	other domain.Arrow,
) int {
	return other.LastUsedAt.Compare(one.LastUsedAt)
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
	state, err := a.stateOf(ctx, extension)
	if err != nil {
		return nil, err
	}
	if !isUsableSoon(state) {
		return nil, nil
	}
	row, err := a.arrow.Get(ctx, extension)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", extension, err)
	}
	return extensionfit.ExtensionFit(parent, *row, a.platform), nil
}
