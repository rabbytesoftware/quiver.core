package graph

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

type (
	Plan           = models.Plan
	PlanEntry      = models.PlanEntry
	ConstrainedDep = models.ConstrainedDep
	DepDiff        = models.DepDiff
)

type Graph interface {
	Resolve(
		ctx context.Context,
		ns domain.Namespace,
	) (Plan, error)

	Unplan(
		ctx context.Context,
		ns domain.Namespace,
	) (Plan, error)

	HasDependents(
		ctx context.Context,
		ns domain.Namespace,
		excludeNs domain.Namespace,
	) (bool, error)

	Orphans(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)

	GetDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)

	SyncDependencies(
		ctx context.Context,
		ns domain.Namespace,
		arrow *domain.Arrow,
	) error

	RemoveDependencies(
		ctx context.Context,
		ns domain.Namespace,
	) error

	DiffDeps(
		current *domain.Arrow,
		next *domain.Arrow,
	) DepDiff

	Declared(
		arrow *domain.Arrow,
	) []domain.Namespace
}

type graphService struct {
	os              domain.OS
	edgeStore       store.DepEdgeStore
	resolveManifest func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error)
	catalogued      func(ctx context.Context, ns domain.Namespace) (domain.Namespace, error)
	depTree         deptree.DepTree
}

func New(
	db *gorm.DB,
	os domain.OS,
	resolveManifest func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error),
	catalogued func(ctx context.Context, ns domain.Namespace) (domain.Namespace, error),
) (Graph, error) {
	edgeStore, err := store.NewDepEdgeStore(db)
	if err != nil {
		return nil, fmt.Errorf("graph: init store: %w", err)
	}

	return newGraph(os, edgeStore, resolveManifest, catalogued), nil
}

func newGraph(
	os domain.OS,
	edgeStore store.DepEdgeStore,
	resolveManifest func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error),
	catalogued func(ctx context.Context, ns domain.Namespace) (domain.Namespace, error),
) Graph {
	return &graphService{
		os:              os,
		edgeStore:       edgeStore,
		resolveManifest: resolveManifest,
		catalogued:      catalogued,
		depTree:         deptree.New(),
	}
}

func (g *graphService) Resolve(
	ctx context.Context,
	ns domain.Namespace,
) (plan Plan, err error) {
	types := make(map[domain.Namespace]domain.DepType)
	ordered, err := g.depTree.Resolve(ctx, ns, func(
		ctx context.Context,
		name domain.Namespace,
	) ([]domain.Namespace, error) {
		arrow, err := g.resolveManifest(ctx, name)
		if err != nil {
			return nil, err
		}
		edges := g.declaredEdges(arrow)
		for _, edge := range edges {
			types[dependencyIdentity(edge)] = edge.Type
		}
		return namesOf(edges), nil
	})
	if err != nil {
		return nil, err
	}

	for _, dep := range ordered {
		if dep == ns {
			continue
		}
		depType, ok := types[dep]
		if !ok {
			depType = domain.ToolDep
		}
		plan = append(plan, PlanEntry{
			Namespace: dep,
			Type:      depType,
		})
	}

	return plan, nil
}

func (g *graphService) Unplan(
	ctx context.Context,
	ns domain.Namespace,
) (Plan, error) {
	plan, err := g.Resolve(ctx, ns)
	if err != nil {
		return nil, err
	}

	result := make(Plan, len(plan))
	copy(result, plan)
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}

	return result, nil
}

func (g *graphService) Orphans(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	plan, err := g.Resolve(ctx, ns)
	if err != nil {
		return nil, err
	}

	var orphans []domain.Namespace
	for _, entry := range plan {
		hasDeps, depErr := g.HasDependents(ctx, entry.Namespace, ns)
		if depErr != nil {
			return nil, fmt.Errorf("orphans: check dependents for %s: %w", entry.Namespace, depErr)
		}
		if hasDeps {
			continue
		}
		orphans = append(orphans, entry.Namespace)
	}

	return orphans, nil
}

func (g *graphService) SyncDependencies(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
) error {
	edges := g.declaredEdges(arrow)

	rows := make([]store.DepEdgeRow, 0, len(edges))
	for _, e := range edges {
		rows = append(rows, store.DepEdgeRow{
			FromNamespace: ns.BareNamespace().String(),
			FromVersion:   ns.Ref(),
			ToNamespace:   e.Namespace.BareNamespace().String(),
			ToVersion:     declaredSelector(e),
			Constraint:    e.Constraint,
			DepType:       string(e.Type),
		})
	}

	return g.edgeStore.Save(ctx, ns.BareNamespace().String(), ns.Ref(), rows)
}

func (g *graphService) RemoveDependencies(
	ctx context.Context,
	ns domain.Namespace,
) error {
	bare := ns.BareNamespace().String()
	if err := g.edgeStore.DeleteFrom(ctx, bare, ns.Ref()); err != nil {
		return err
	}
	return g.edgeStore.DeleteTo(ctx, bare, ns.Ref())
}

func dependencyIdentity(
	edge domain.DependencyEdge,
) domain.Namespace {
	bare := edge.Namespace.BareNamespace()
	selector := declaredSelector(edge)
	if selector == "" {
		return bare
	}
	return bare.WithRef(selector)
}

func declaredSelector(
	edge domain.DependencyEdge,
) string {
	if edge.Constraint != "" {
		return edge.Constraint
	}
	return edge.Namespace.Ref()
}
