package graph

import (
	"context"
	"fmt"
	"strings"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (g *graphService) VersionDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	rows, err := g.edgeStore.EdgesToBare(ctx, ns.BareNamespace().String())
	if err != nil {
		return nil, fmt.Errorf("version dependents of %s: %w", ns, err)
	}
	dependents := make([]domain.Namespace, 0, len(rows))
	for _, row := range rows {
		if !namesVersion(row, ns.Ref()) {
			continue
		}
		dependents = append(dependents, domain.Namespace(row.FromNamespace).WithRef(row.FromVersion))
	}
	return dependents, nil
}

func namesVersion(
	row store.DepEdgeRow,
	ref string,
) bool {
	return row.ToVersion == "" || strings.EqualFold(row.ToVersion, ref)
}
