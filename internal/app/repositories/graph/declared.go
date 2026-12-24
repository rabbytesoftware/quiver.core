package graph

import (
	"slices"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (g *graphService) Declared(
	arrow *domain.Arrow,
) []domain.Namespace {
	return namesOf(g.declaredEdges(arrow))
}

func namesOf(
	edges []domain.DependencyEdge,
) []domain.Namespace {
	names := make([]domain.Namespace, 0, len(edges))
	for _, edge := range edges {
		names = append(names, dependencyIdentity(edge))
	}
	return names
}

func (g *graphService) declaredEdges(
	arrow *domain.Arrow,
) []domain.DependencyEdge {
	if arrow == nil {
		return []domain.DependencyEdge{}
	}
	target := arrow.Targets[g.os]
	edges := make([]domain.DependencyEdge, 0, len(target.Tools)+len(target.Services))
	edges = declareAs(edges, target.Tools, domain.ToolDep)
	return declareAs(edges, target.Services, domain.ServiceDep)
}

func declareAs(
	edges []domain.DependencyEdge,
	declared []domain.DependencyEdge,
	depType domain.DepType,
) []domain.DependencyEdge {
	for _, edge := range declared {
		edge.Type = depType
		edges = replaceOrAdd(edges, edge)
	}
	return edges
}

func replaceOrAdd(
	edges []domain.DependencyEdge,
	edge domain.DependencyEdge,
) []domain.DependencyEdge {
	i := slices.IndexFunc(edges, func(other domain.DependencyEdge) bool {
		return dependencyIdentity(other) == dependencyIdentity(edge)
	})
	if i < 0 {
		return append(edges, edge)
	}
	edges[i] = edge
	return edges
}
