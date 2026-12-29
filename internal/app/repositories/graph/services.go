package graph

import (
	"context"
	"fmt"
	"slices"
	"strings"

	graphinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal"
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
	services := make([]domain.Namespace, len(arrow.Targets[g.os].Services))
	for i, edge := range arrow.Targets[g.os].Services {
		services[i] = dependencyIdentity(edge)
	}
	return graphinternal.DedupNamespaces(services), nil
}

func (g *graphService) ServiceDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	rows, err := g.edgeStore.EdgesToBare(ctx, ns.BareNamespace().String())
	if err != nil {
		return nil, fmt.Errorf("service dependents of %s: %w", ns, err)
	}
	rows = slices.DeleteFunc(rows, func(row store.DepEdgeRow) bool {
		namesThis := row.ToVersion == "" || strings.EqualFold(row.ToVersion, ns.Ref())
		return !namesThis || row.DepType != string(domain.ServiceDep)
	})
	dependents := make([]domain.Namespace, len(rows))
	for i, row := range rows {
		dependents[i] = domain.Namespace(row.FromNamespace).WithRef(row.FromVersion)
	}
	return dependents, nil
}
