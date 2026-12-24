package deps

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (d *deps) Dependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	hasAnother, err := d.hasAnotherVersion(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("other versions of %s: %w", ns, err)
	}
	needers, matches := d.graph.GetDependents, namesRow
	if hasAnother {
		needers, matches = d.graph.GetVersionDependents, namesVersion
	}
	dependents, err := needers(ctx, ns)
	if err != nil {
		return nil, err
	}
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
