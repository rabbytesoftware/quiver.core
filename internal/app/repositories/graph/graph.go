package graph

import (
	"cmp"
	"context"
	"fmt"
<<<<<<< HEAD
=======
	"slices"
>>>>>>> 0bde1c23

	"gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

type Graph interface {
	Resolve(
		ctx context.Context,
		ns domain.Namespace,
	) (models.Plan, error)

	GetDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)
	GetVersionDependents(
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
	) models.DepDiff

	Declared(
		arrow *domain.Arrow,
	) []domain.Namespace

	Services(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)

	ServiceDependents(
		ctx context.Context,
		ns domain.Namespace,
	) ([]domain.Namespace, error)

	LinkExtension(
		ctx context.Context,
		extension domain.Namespace,
		parent domain.Namespace,
	) error

	UnlinkExtension(
		ctx context.Context,
		extension domain.Namespace,
	) error

	ExtensionsOf(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Namespace, error)

	ParentOf(
		ctx context.Context,
		extension domain.Namespace,
	) (parent domain.Namespace, linked bool, err error)
}

type graphService struct {
	*Links

	os              domain.OS
	edgeStore       store.DepEdgeStore
	resolveManifest func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error)
	depTree deptree.DepTree
}

func New(
	db *gorm.DB,
	os domain.OS,
<<<<<<< HEAD
	resolveManifest func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error),
=======
	resolveManifest func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error),
	links *Links,
>>>>>>> 0bde1c23
) (Graph, error) {
	edgeStore, err := store.NewDepEdgeStore(db)
	if err != nil {
		return nil, fmt.Errorf("graph: init store: %w", err)
	}

<<<<<<< HEAD
	return newGraph(os, edgeStore, resolveManifest), nil
=======
	return &graphService{
		Links:           links,
		os:              os,
		edgeStore:       edgeStore,
		resolveManifest: resolveManifest,
		depTree:         deptree.New(),
	}, nil
>>>>>>> 0bde1c23
}

func newGraph(
	os domain.OS,
	edgeStore store.DepEdgeStore,
	resolveManifest func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error),
) Graph {
	return &graphService{
		os:              os,
		edgeStore:       edgeStore,
		resolveManifest: resolveManifest,
		depTree:         deptree.New(),
	}
}

<<<<<<< HEAD
=======
func (g *graphService) Resolve(
	ctx context.Context,
	ns domain.Namespace,
) (Plan, error) {
	types := make(map[domain.Namespace]domain.DepType)
	children := func(
		ctx context.Context,
		dep domain.Namespace,
	) ([]domain.Namespace, error) {
		return g.childrenOf(ctx, dep, types)
	}
	ordered, err := g.depTree.Resolve(ctx, ns, children)
	if err != nil {
		return nil, err
	}

	var plan Plan
	for _, dep := range ordered {
		if dep == ns {
			continue
		}
		plan = append(plan, PlanEntry{Namespace: dep, Type: cmp.Or(types[dep], domain.ToolDep)})
	}

	return plan, nil
}

func (g *graphService) childrenOf(
	ctx context.Context,
	ns domain.Namespace,
	types map[domain.Namespace]domain.DepType,
) (children []domain.Namespace, err error) {
	m, err := g.resolveManifest(ctx, ns)
	if err != nil {
		return nil, err
	}
	target := m.Targets[g.os]
	for _, tool := range target.Tools {
		types[tool.Identity()] = domain.ToolDep
		children = append(children, tool.Identity())
	}
	for _, service := range target.Services {
		types[service.Identity()] = domain.ServiceDep
		children = append(children, service.Identity())
	}
	return graphinternal.DedupNamespaces(children), nil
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

func (g *graphService) HasDependents(
	ctx context.Context,
	ns domain.Namespace,
	excludeNs domain.Namespace,
) (bool, error) {
	rows, err := g.edgesTo(ctx, ns)
	excluded := excludeNs.BareNamespace().String()
	return slices.ContainsFunc(rows, func(row store.DepEdgeRow) bool { return row.FromNamespace != excluded }), err
}

func (g *graphService) edgesTo(
	ctx context.Context,
	ns domain.Namespace,
) ([]store.DepEdgeRow, error) {
	rows, err := g.edgeStore.EdgesToBare(ctx, ns.BareNamespace().String())
	if err != nil {
		return nil, fmt.Errorf("edges to %s: %w", ns, err)
	}
	return slices.DeleteFunc(rows, func(row store.DepEdgeRow) bool { return !namesVersion(row, ns) }), nil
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

func (g *graphService) GetDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	rows, err := g.edgesTo(ctx, ns)
	if err != nil {
		return nil, err
	}
	return dependentsOf(rows), nil
}

func dependentsOf(
	rows []store.DepEdgeRow,
) (dependents []domain.Namespace) {
	for _, row := range rows {
		dependents = append(dependents, domain.Namespace(row.FromNamespace).WithRef(row.FromVersion))
	}
	return dependents
}

func (g *graphService) Services(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	arrow, err := g.resolveManifest(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("services of %s: %w", ns, err)
	}
	services := make([]domain.Namespace, 0, len(arrow.Targets[g.os].Services))
	for _, edge := range arrow.Targets[g.os].Services {
		services = append(services, edge.Identity())
	}
	return graphinternal.DedupNamespaces(services), nil
}

func (g *graphService) ServiceDependents(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Namespace, error) {
	rows, err := g.edgesTo(ctx, ns)
	if err != nil {
		return nil, fmt.Errorf("service dependents of %s: %w", ns, err)
	}
	isTool := func(row store.DepEdgeRow) bool { return row.DepType != string(domain.ServiceDep) }
	return dependentsOf(slices.DeleteFunc(rows, isTool)), nil
}

func namesVersion(
	row store.DepEdgeRow,
	ns domain.Namespace,
) bool {
	return ns.Ref() == "" || domain.DependencyEdge{Namespace: ns.BareNamespace(), Constraint: row.ToVersion}.Means(ns)
}

>>>>>>> 0bde1c23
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
			ToVersion:     e.Selector(),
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
	return g.edgeStore.DeleteFrom(ctx, ns.BareNamespace().String(), ns.Ref())
}

<<<<<<< HEAD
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
=======
func (g *graphService) DiffDeps(
	old *domain.Arrow,
	new *domain.Arrow,
) DepDiff {
	oldEdges := graphinternal.CollectEdgesForOS(old, g.os)
	newEdges := graphinternal.CollectEdgesForOS(new, g.os)

	oldByBare := make(map[domain.Namespace]domain.DependencyEdge, len(oldEdges))
	for _, e := range oldEdges {
		oldByBare[e.Namespace.BareNamespace()] = e
	}

	newByBare := make(map[domain.Namespace]domain.DependencyEdge, len(newEdges))
	for _, e := range newEdges {
		newByBare[e.Namespace.BareNamespace()] = e
	}

	var added []domain.DependencyEdge
	for bare, e := range newByBare {
		if _, exists := oldByBare[bare]; !exists {
			added = append(added, e)
		}
	}

	var removed []domain.DependencyEdge
	for bare, e := range oldByBare {
		if _, exists := newByBare[bare]; !exists {
			removed = append(removed, e)
		}
	}

	var constrained []ConstrainedDep
	for bare, oldEdge := range oldByBare {
		newEdge, exists := newByBare[bare]
		if !exists {
			continue
		}
		if oldEdge.Selector() == newEdge.Selector() {
			continue
		}
		constrained = append(constrained, ConstrainedDep{
			Namespace:     bare,
			OldConstraint: oldEdge.Selector(),
			NewConstraint: newEdge.Selector(),
		})
	}

	return DepDiff{
		Added:       added,
		Removed:     removed,
		Constrained: constrained,
	}
>>>>>>> 0bde1c23
}
