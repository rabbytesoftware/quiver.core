package graph

import (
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
	seen := make(map[domain.Namespace]bool, len(target.Tools)+len(target.Services))
	edges := make([]domain.DependencyEdge, 0, len(target.Tools)+len(target.Services))
	edges = appendUnseen(edges, seen, target.Tools, domain.ToolDep)
	return appendUnseen(edges, seen, target.Services, domain.ServiceDep)
}

func appendUnseen(
	edges []domain.DependencyEdge,
	seen map[domain.Namespace]bool,
	declared []domain.DependencyEdge,
	depType domain.DepType,
) []domain.DependencyEdge {
	for _, edge := range declared {
		name := dependencyIdentity(edge)
		if seen[name] {
			continue
		}
		seen[name] = true
		edge.Type = depType
		edges = append(edges, edge)
	}
	return edges
}
