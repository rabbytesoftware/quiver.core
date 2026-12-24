package graph

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (g *graphService) Resolve(
	ctx context.Context,
	ns domain.Namespace,
) (models.Plan, error) {
	types := make(map[domain.Namespace]domain.DepType)
	ordered, err := g.depTree.Resolve(ctx, ns, func(
		ctx context.Context,
		name domain.Namespace,
	) ([]domain.Namespace, error) {
		return g.dependenciesOf(ctx, name, types)
	})
	if err != nil {
		return nil, err
	}
	return planOf(ns, ordered, types), nil
}

func (g *graphService) dependenciesOf(
	ctx context.Context,
	ns domain.Namespace,
	types map[domain.Namespace]domain.DepType,
) ([]domain.Namespace, error) {
	arrow, err := g.resolveManifest(ctx, ns)
	if err != nil {
		return nil, err
	}
	edges := g.declaredEdges(arrow)
	for _, edge := range edges {
		types[dependencyIdentity(edge)] = edge.Type
	}
	return namesOf(edges), nil
}

func planOf(
	root domain.Namespace,
	ordered []domain.Namespace,
	types map[domain.Namespace]domain.DepType,
) (plan models.Plan) {
	for _, dep := range ordered {
		if dep == root {
			continue
		}
		plan = append(plan, models.PlanEntry{Namespace: dep, Type: typeOf(dep, types)})
	}
	return plan
}

func typeOf(
	dep domain.Namespace,
	types map[domain.Namespace]domain.DepType,
) domain.DepType {
	if depType, ok := types[dep]; ok {
		return depType
	}
	return domain.ToolDep
}
