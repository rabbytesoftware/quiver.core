package graph

import (
	"slices"

	graphinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (g *graphService) Declared(
	arrow *domain.Arrow,
) []domain.Namespace {
	target := arrow.Targets[g.os]
	names := make([]domain.Namespace, 0, len(target.Tools)+len(target.Services))
	for _, edge := range slices.Concat(target.Tools, target.Services) {
		names = append(names, dependencyIdentity(edge))
	}
	return graphinternal.DedupNamespaces(names)
}
