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
	rows, err := g.edgeStore.EdgesToBare(ctx, ns.BareNamespace().String())
	if err != nil {
		return nil, fmt.Errorf("dependents of %s: %w", ns, err)
	}
	dependents := make([]domain.Namespace, 0, len(rows))
	for _, row := range rows {
		dependent := domain.Namespace(row.FromNamespace).WithRef(row.FromVersion)
		if !needsVersion(row, ns.Ref()) || slices.Contains(dependents, dependent) {
			continue
		}
		dependents = append(dependents, dependent)
	}
	return dependents, nil
}

func needsVersion(
	row store.DepEdgeRow,
	ref string,
) bool {
	return ref == "" || row.ToVersion == "" || strings.EqualFold(row.ToVersion, ref)
}
