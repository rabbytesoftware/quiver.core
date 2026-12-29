package graph

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	graphinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal"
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

type Placements interface {
	PlaceExtension(
		ctx context.Context,
		extension domain.Namespace,
		parent domain.Namespace,
	) error

	ReleaseExtension(
		ctx context.Context,
		extension domain.Namespace,
	) error

	ParentOf(
		ctx context.Context,
		extension domain.Namespace,
	) (parent domain.Namespace, isPlaced bool, err error)
}

type Extensions interface {
	ExtensionsOf(
		ctx context.Context,
		parent domain.Namespace,
	) ([]domain.Namespace, error)
}

type Graph interface {
	Placements
	Extensions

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
		old, new *domain.Arrow,
	) DepDiff
}

type graphService struct {
	os              domain.OS
	edgeStore       store.DepEdgeStore
	resolveManifest func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error)
	depTree         deptree.DepTree
}

// New builds the dependency graph over db. resolveManifest is injected so graph
// does not depend on vault or manifold.
//
// graph subscribes to nothing. It used to keep its own arrow.added projection
// alongside the SyncDependencies the container wires, which left two
// unsequenced writers racing for the same edge rows with different contents.
// The container callback is now the only writer.
func New(
	db *gorm.DB,
	os domain.OS,
	resolveManifest func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error),
) (Graph, error) {
	edgeStore, err := store.NewDepEdgeStore(db)
	if err != nil {
		return nil, fmt.Errorf("graph: init store: %w", err)
	}

	return &graphService{
		os:              os,
		edgeStore:       edgeStore,
		resolveManifest: resolveManifest,
		depTree:         deptree.New(),
	}, nil
}

func NewTestable(
	os domain.OS,
	edgeStore store.DepEdgeStore,
	resolveManifest func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error),
) Graph {
	return &graphService{
		os:              os,
		edgeStore:       edgeStore,
		resolveManifest: resolveManifest,
		depTree:         deptree.New(),
	}
}

func (g *graphService) Resolve(
	ctx context.Context,
	ns domain.Namespace,
) (Plan, error) {
	typeIndex := make(map[domain.Namespace]domain.DepType)

	resolver := func(
		ctx context.Context,
		depNs domain.Namespace,
	) ([]domain.Namespace, error) {
		m, err := g.resolveManifest(ctx, depNs)
		if err != nil {
			return nil, err
		}

		target, ok := m.Targets[g.os]
		if !ok {
			return nil, nil
		}

		var children []domain.Namespace
		for _, edge := range target.Tools {
			resolved := dependencyIdentity(edge)
			typeIndex[resolved] = domain.ToolDep
			children = append(children, resolved)
		}

		for _, edge := range target.Services {
			resolved := dependencyIdentity(edge)
			typeIndex[resolved] = domain.ServiceDep
			children = append(children, resolved)
		}

		return graphinternal.DedupNamespaces(children), nil
	}

	ordered, err := g.depTree.Resolve(ctx, ns, resolver)
	if err != nil {
		return nil, err
	}

	var plan Plan
	for _, dep := range ordered {
		if dep == ns {
			continue
		}
		depType, ok := typeIndex[dep]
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

func (g *graphService) HasDependents(
	ctx context.Context,
	ns domain.Namespace,
	excludeNs domain.Namespace,
) (bool, error) {
	return g.edgeStore.HasAnyDependents(
		ctx,
		ns.BareNamespace().String(),
		ns.Ref(),
		excludeNs.BareNamespace().String(),
	)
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
	rows, err := g.edgeStore.EdgesTo(ctx, ns.BareNamespace().String(), ns.Ref())
	if err != nil {
		return nil, err
	}

	var dependents []domain.Namespace
	for _, row := range rows {
		dependents = append(dependents, domain.Namespace(row.FromNamespace).WithRef(row.FromVersion))
	}

	return dependents, nil
}

func (g *graphService) SyncDependencies(
	ctx context.Context,
	ns domain.Namespace,
	arrow *domain.Arrow,
) error {
	edges := graphinternal.CollectEdgesForOS(arrow, g.os)

	rows := make([]store.DepEdgeRow, 0, len(edges))
	for _, e := range edges {
		if arrow.Extends != nil && e.Namespace.BareNamespace() == arrow.Extends.Arrow {
			continue
		}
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

// RemoveDependencies drops both halves of a forgotten arrow's edges: what it
// declared, and what pointed at it.
//
// Both halves are scoped to the ref. namespace@ref is the primary identity here
// — pkg@v1.0 and pkg@v2.0 coexist as distinct arrows — so forgetting one ref
// must not touch the edges of another. Deleting every incoming edge by bare
// namespace took `parent -> dep@v2` out with `dep@v1`, after which
// HasDependents(dep@v2) answered false while a parent still needed it, and
// dep@v2 could be removed out from under that parent.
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
		if oldEdge.Constraint == newEdge.Constraint {
			continue
		}
		constrained = append(constrained, ConstrainedDep{
			Namespace:     bare,
			OldConstraint: oldEdge.Constraint,
			NewConstraint: newEdge.Constraint,
		})
	}

	return DepDiff{
		Added:       added,
		Removed:     removed,
		Constrained: constrained,
	}
}

// dependencyIdentity is the row a dependency edge installs: the selector the
// dependent declared, never the ref it resolves to today. A bare declaration
// stays bare; the install that first adds it decides its identity.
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

func (g *graphService) PlaceExtension(
	ctx context.Context,
	extension domain.Namespace,
	parent domain.Namespace,
) error {
	if err := g.edgeStore.Place(ctx, extension, parent); err != nil {
		return fmt.Errorf("place %s in %s: %w", extension, parent, err)
	}
	return nil
}

func (g *graphService) ReleaseExtension(
	ctx context.Context,
	extension domain.Namespace,
) error {
	if err := g.edgeStore.Release(ctx, extension); err != nil {
		return fmt.Errorf("release %s: %w", extension, err)
	}
	return nil
}

func (g *graphService) ParentOf(
	ctx context.Context,
	extension domain.Namespace,
) (parent domain.Namespace, isPlaced bool, err error) {
	parent, isPlaced, err = g.edgeStore.ParentOf(ctx, extension)
	if err != nil {
		return "", false, fmt.Errorf("parent of %s: %w", extension, err)
	}
	return parent, isPlaced, nil
}

func (g *graphService) ExtensionsOf(
	ctx context.Context,
	parent domain.Namespace,
) ([]domain.Namespace, error) {
	rows, err := g.edgeStore.EdgesTo(ctx, parent.BareNamespace().String(), parent.Ref())
	if err != nil {
		return nil, fmt.Errorf("extensions of %s: %w", parent, err)
	}
	var extensions []domain.Namespace
	for _, row := range rows {
		if row.DepType != string(domain.ExtendsDep) {
			continue
		}
		extensions = append(extensions, domain.Namespace(row.FromNamespace).WithRef(row.FromVersion))
	}
	return extensions, nil
}
