package graph

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (g *graphService) GetDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	return g.dependentsWhere(ctx, ns, func(row store.DepEdgeRow) bool {
		return ns.Ref() == "" || row.ToVersion == "" || strings.EqualFold(row.ToVersion, ns.Ref())
	})
}

func (g *graphService) GetVersionDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	return g.dependentsWhere(ctx, ns, func(row store.DepEdgeRow) bool { return strings.EqualFold(row.ToVersion, ns.Ref()) })
}

func (g *graphService) dependentsWhere(
	ctx context.Context,
	ns domain.Namespace,
	isNeed func(
		row store.DepEdgeRow,
	) bool,
) ([]domain.Namespace, error) {
	rows, err := g.edgeStore.EdgesToBare(ctx, ns.BareNamespace().String())
	if err != nil {
		return nil, fmt.Errorf("dependents of %s: %w", ns, err)
	}
	dependents := make([]domain.Namespace, 0, len(rows))
	for _, row := range rows {
		dependent := domain.Namespace(row.FromNamespace).WithRef(row.FromVersion)
		if !isNeed(row) || slices.Contains(dependents, dependent) {
			continue
		}
		dependents = append(dependents, dependent)
	}
	return dependents, nil
}
