package keeping

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (k *Keeping) Dependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	hasAnother, err := k.hasAnotherVersion(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("other versions of %s: %w", ns, err)
	}
	if hasAnother {
		return k.VersionDependents(ctx, ns)
	}
	dependents, err := k.Table.GetDependents(ctx, ns)
	if err != nil {
		return nil, err
	}
	return k.withKeepers(ctx, ns, dependents, domain.Namespace.Names)
}

func (k *Keeping) VersionDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	dependents, err := k.Table.GetVersionDependents(ctx, ns)
	if err != nil {
		return nil, err
	}
	return k.withKeepers(ctx, ns, dependents, namesVersion)
}

func (k *Keeping) withKeepers(
	ctx context.Context,
	ns domain.Namespace,
	dependents []domain.Namespace,
	matches func(
		name domain.Namespace,
		row domain.Namespace,
	) bool,
) ([]domain.Namespace, error) {
	keeping, err := k.keepersOf(ctx, func(name domain.Namespace) bool { return matches(name, ns) })
	if err != nil {
		return nil, err
	}
	others := joined(dependents, keeping)
	return slices.DeleteFunc(others, func(other domain.Namespace) bool { return other == ns }), nil
}

func namesVersion(
	name domain.Namespace,
	row domain.Namespace,
) bool {
	return name.BareNamespace() == row.BareNamespace() && strings.EqualFold(name.Ref(), row.Ref())
}

func (k *Keeping) hasAnotherVersion(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	versions, err := k.Rows.ListRepository(ctx, ns)
	if err != nil {
		return false, err
	}
	for _, version := range versions {
		if version.Namespace == ns || version.Namespace.BareNamespace() != ns.BareNamespace() {
			continue
		}
		state, err := k.States.GetState(ctx, version.Namespace)
		if err != nil {
			return false, fmt.Errorf("get state of %s: %w", version.Namespace, err)
		}
		if isInstalled(state) {
			return true, nil
		}
	}
	return false, nil
}

func isInstalled(
	state domain.ArrowState,
) bool {
	return isPresent(state) && state != domain.ArrowStateInstalling && state != domain.ArrowStateUninstalling
}

func joined(
	lists ...[]domain.Namespace,
) []domain.Namespace {
	names := slices.Concat(lists...)
	slices.Sort(names)
	return slices.Compact(names)
}

func isPresent(
	state domain.ArrowState,
) bool {
	return state != "" && state != domain.ArrowStateAbsent && state != domain.ArrowStateRemoved
}
