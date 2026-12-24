package graph

import (
	"context"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (g *graphService) HasDependents(
	ctx context.Context,
	ns domain.Namespace,
	excludeNs domain.Namespace,
) (bool, error) {
	dependents, err := g.GetDependents(ctx, ns)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(dependents, func(dependent domain.Namespace) bool {
		return !covers(excludeNs, dependent)
	}), nil
}

func (g *graphService) GetDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	rows, err := g.versionDependents(ctx, ns)
	if err != nil {
		return nil, err
	}
	dependents := make([]domain.Namespace, 0, len(rows))
	for _, row := range rows {
		dependent := domain.Namespace(row.FromNamespace).WithRef(row.FromVersion)
		if slices.Contains(dependents, dependent) {
			continue
		}
		dependents = append(dependents, dependent)
	}
	return dependents, nil
}

func covers(
	name domain.Namespace,
	row domain.Namespace,
) bool {
	return name.BareNamespace() == row.BareNamespace() &&
		(name.Ref() == "" || strings.EqualFold(name.Ref(), row.Ref()))
}
