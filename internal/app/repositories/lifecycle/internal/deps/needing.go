package deps

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Needing interface {
	Dependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	HasInstalledDependent(
		ctx context.Context,
		ns domain.Namespace,
	) (bool, error)
	VersionDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
}

func (d *deps) Dependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	hasAnother, err := d.hasAnotherVersion(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("other versions of %s: %w", ns, err)
	}
	if hasAnother {
		return d.VersionDependents(ctx, ns)
	}
	dependents, err := d.graph.GetDependents(ctx, ns)
	if err != nil {
		return nil, err
	}
	return d.withKeepers(ctx, ns, dependents, domain.Namespace.Names)
}

func (d *deps) VersionDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	dependents, err := d.graph.GetVersionDependents(ctx, ns)
	if err != nil {
		return nil, err
	}
	return d.withKeepers(ctx, ns, dependents, namesVersion)
}

func (d *deps) withKeepers(
	ctx context.Context,
	ns domain.Namespace,
	dependents []domain.Namespace,
	matches func(
		name domain.Namespace,
		row domain.Namespace,
	) bool,
) ([]domain.Namespace, error) {
	installed := &keepers{arrow: d.arrow, runtime: d.runtime}
	keeping, err := installed.of(ctx, func(name domain.Namespace) bool { return matches(name, ns) })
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

func (d *deps) hasAnotherVersion(
	ctx context.Context,
	ns domain.Namespace,
) (bool, error) {
	versions, err := d.arrow.ListRepository(ctx, ns)
	if err != nil {
		return false, err
	}
	for _, version := range versions {
		if version.Namespace == ns || version.Namespace.BareNamespace() != ns.BareNamespace() {
			continue
		}
		state, err := d.runtime.GetState(ctx, version.Namespace)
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
