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
}

type graphService struct {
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
	resolveManifest func(
		ctx context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error),
) (Graph, error) {
	edgeStore, err := store.NewDepEdgeStore(db)
	if err != nil {
		return nil, fmt.Errorf("graph: init store: %w", err)
	}

	return newGraph(os, edgeStore, resolveManifest), nil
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
