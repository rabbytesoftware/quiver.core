package graph

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (g *graphService) Services(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	arrow, err := g.resolveManifest(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("services of %s: %w", ns, err)
	}
	return namesOf(slices.DeleteFunc(g.declaredEdges(arrow), isTool)), nil
}

func isTool(
	edge domain.DependencyEdge,
) bool {
	return edge.Type != domain.ServiceDep
}

func (g *graphService) ServiceDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	return g.dependentsWhere(ctx, ns, func(row store.DepEdgeRow) bool {
		namesThis := row.ToVersion == "" || strings.EqualFold(row.ToVersion, ns.Ref())
		return namesThis && row.DepType == string(domain.ServiceDep)
	})
}
