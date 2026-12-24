package graph

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (g *graphService) GetDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	return g.dependentsWhere(ctx, ns, func(ref string) bool {
		return ns.Ref() == "" || ref == "" || strings.EqualFold(ref, ns.Ref())
	})
}

func (g *graphService) GetVersionDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	return g.dependentsWhere(ctx, ns, func(ref string) bool { return strings.EqualFold(ref, ns.Ref()) })
}

func (g *graphService) dependentsWhere(
	ctx context.Context,
	ns domain.Namespace,
	isNeed func(
		ref string,
	) bool,
) ([]domain.Namespace, error) {
	rows, err := g.edgeStore.EdgesToBare(ctx, ns.BareNamespace().String())
	if err != nil {
		return nil, fmt.Errorf("dependents of %s: %w", ns, err)
	}
	dependents := make([]domain.Namespace, 0, len(rows))
	for _, row := range rows {
		dependent := domain.Namespace(row.FromNamespace).WithRef(row.FromVersion)
		if !isNeed(row.ToVersion) || slices.Contains(dependents, dependent) {
			continue
		}
		dependents = append(dependents, dependent)
	}
	return dependents, nil
}
