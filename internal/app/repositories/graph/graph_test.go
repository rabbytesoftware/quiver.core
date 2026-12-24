package graph_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

// ─── errStore: mock DepEdgeStore that returns errors ─────────────────────────

type errStore struct {
	saveErr        error
	deleteFromErr  error
	deleteToErr    error
	edgesToBareErr error
}

func (e *errStore) Save(_ context.Context, _, _ string, _ []store.DepEdgeRow) error {
	return e.saveErr
}
func (e *errStore) DeleteFrom(_ context.Context, _, _ string) error { return e.deleteFromErr }
func (e *errStore) DeleteTo(_ context.Context, _, _ string) error   { return e.deleteToErr }
func (e *errStore) EdgesToBare(_ context.Context, _ string) ([]store.DepEdgeRow, error) {
	return nil, e.edgesToBareErr
}

var testOS = domain.OSDarwinARM64

func newTestStore(t *testing.T) store.DepEdgeStore {
	t.Helper()
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	s, err := store.NewDepEdgeStore(db)
	require.NoError(t, err)
	return s
}

func newGraph(
	t *testing.T,
	edgeStore store.DepEdgeStore,
	resolveManifest func(ctx context.Context, ns domain.Namespace) (*domain.Arrow, error),
) graph.Graph {
	t.Helper()
	return graph.NewTestable(testOS, edgeStore, resolveManifest)
}

func arrowWithTools(ns domain.Namespace, deps ...domain.Namespace) *domain.Arrow {
	var tools []domain.DependencyEdge
	for _, d := range deps {
		tools = append(tools, domain.DependencyEdge{Namespace: d})
	}
	return &domain.Arrow{
		Namespace: ns,
		Targets: map[domain.OS]domain.Target{
			testOS: {Tools: tools},
		},
	}
}

func arrowWithServices(ns domain.Namespace, deps ...domain.Namespace) *domain.Arrow {
	var services []domain.DependencyEdge
	for _, d := range deps {
		services = append(services, domain.DependencyEdge{Namespace: d})
	}
	return &domain.Arrow{
		Namespace: ns,
		Targets: map[domain.OS]domain.Target{
			testOS: {Services: services},
		},
	}
}

func TestResolve_NoDeps(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/pkg@v1")
	resolveManifest := func(_ context.Context, n domain.Namespace) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: n}, nil
	}

	g := newGraph(t, newTestStore(t), resolveManifest)
	plan, err := g.Resolve(context.Background(), ns)
	require.NoError(t, err)
	assert.Empty(t, plan)
}

func TestResolve_WithToolDep(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/pkg@v1")
	depNs := domain.Namespace("github.com/user/dep@v1")

	resolveManifest := func(_ context.Context, n domain.Namespace) (*domain.Arrow, error) {
		switch n.BareNamespace() {
		case ns.BareNamespace():
			return arrowWithTools(n, depNs), nil
		default:
			return &domain.Arrow{Namespace: n}, nil
		}
	}

	g := newGraph(t, newTestStore(t), resolveManifest)
	plan, err := g.Resolve(context.Background(), ns)
	require.NoError(t, err)
	require.Len(t, plan, 1)
	assert.Equal(t, domain.ToolDep, plan[0].Type)
}

func TestResolve_WithServiceDep(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/pkg@v1")
	depNs := domain.Namespace("github.com/user/svc@v1")

	resolveManifest := func(_ context.Context, n domain.Namespace) (*domain.Arrow, error) {
		switch n.BareNamespace() {
		case ns.BareNamespace():
			return arrowWithServices(n, depNs), nil
		default:
			return &domain.Arrow{Namespace: n}, nil
		}
	}

	g := newGraph(t, newTestStore(t), resolveManifest)
	plan, err := g.Resolve(context.Background(), ns)
	require.NoError(t, err)
	require.Len(t, plan, 1)
	assert.Equal(t, domain.ServiceDep, plan[0].Type)
}

func TestResolve_ManifestError(
	t *testing.T,
) {
	ns := domain.Namespace("github.com/user/pkg@v1")
	resolveManifest := func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) {
		return nil, errors.New("manifest error")
	}

	g := newGraph(t, newTestStore(t), resolveManifest)
	_, err := g.Resolve(context.Background(), ns)
	require.Error(t, err)
}

func declaring(root domain.Namespace, edges ...domain.DependencyEdge) func(context.Context, domain.Namespace) (*domain.Arrow, error) {
	return func(_ context.Context, n domain.Namespace) (*domain.Arrow, error) {
		if n == root {
			return &domain.Arrow{
				Namespace: n,
				Targets:   map[domain.OS]domain.Target{testOS: {Tools: edges}},
			}, nil
		}
		return &domain.Arrow{Namespace: n}, nil
	}
}

func declared(ns string) domain.DependencyEdge {
	n := domain.Namespace(ns)
	return domain.DependencyEdge{Namespace: n, Constraint: n.Ref(), Type: domain.ToolDep}
}

func TestResolve_DependencyIdentityIsTheDeclaredSelector(
	t *testing.T,
) {
	root := domain.Namespace("github.com/user/pkg@v1")

	testCases := []struct {
		name string
		edge domain.DependencyEdge
		want domain.Namespace
	}{
		{"bare declaration stays bare", declared("github.com/user/dep"), "github.com/user/dep"},
		{"pin", declared("github.com/user/dep@v1.0.0"), "github.com/user/dep@v1.0.0"},
		{"constraint is not resolved to a tag", declared("github.com/user/dep@v1.*"), "github.com/user/dep@v1.*"},
		{"channel", declared("github.com/user/dep@stable"), "github.com/user/dep@stable"},
		{
			"constraint without a ref on the namespace",
			domain.DependencyEdge{Namespace: "github.com/user/dep", Constraint: "v2.*"},
			"github.com/user/dep@v2.*",
		},
		{
			"ref on the namespace without a constraint",
			domain.DependencyEdge{Namespace: "github.com/user/dep@v3"},
			"github.com/user/dep@v3",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGraph(t, newTestStore(t), declaring(root, tc.edge))

			plan, err := g.Resolve(context.Background(), root)

			require.NoError(t, err)
			require.Len(t, plan, 1)
			assert.Equal(t, tc.want, plan[0].Namespace)
		})
	}
}

func TestResolve_TypesAndRootAreKeyedByIdentity(
	t *testing.T,
) {
	root := domain.Namespace("github.com/user/pkg@v2")
	svc := domain.Namespace("github.com/user/dep@v1.*")
	tool := domain.Namespace("github.com/user/dep@v2.*")
	olderRoot := domain.Namespace("github.com/user/pkg@v1.*")

	g := newGraph(t, newTestStore(t), func(_ context.Context, n domain.Namespace) (*domain.Arrow, error) {
		if n != root {
			return &domain.Arrow{Namespace: n}, nil
		}
		return &domain.Arrow{
			Namespace: n,
			Targets: map[domain.OS]domain.Target{testOS: {
				Services: []domain.DependencyEdge{declared(svc.String())},
				Tools:    []domain.DependencyEdge{declared(tool.String()), declared(olderRoot.String())},
			}},
		}, nil
	})

	plan, err := g.Resolve(context.Background(), root)

	require.NoError(t, err)
	types := make(map[domain.Namespace]domain.DepType, len(plan))
	for _, entry := range plan {
		types[entry.Namespace] = entry.Type
	}
	assert.Equal(t, map[domain.Namespace]domain.DepType{
		svc:       domain.ServiceDep,
		tool:      domain.ToolDep,
		olderRoot: domain.ToolDep,
	}, types)
}

func TestResolve_DeclaredAsToolAndService_IsAService(
	t *testing.T,
) {
	const (
		root  = domain.Namespace("github.com/user/pkg@v1")
		redis = domain.Namespace("github.com/user/redis@stable")
		steam = domain.Namespace("github.com/user/steam@stable")
	)
	arrow := arrowWithTools(root, redis, steam)
	target := arrow.Targets[testOS]
	target.Services = []domain.DependencyEdge{{Namespace: redis}}
	arrow.Targets[testOS] = target
	g := newGraph(t, newTestStore(t), func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		if ns == root {
			return arrow, nil
		}
		return &domain.Arrow{Namespace: ns}, nil
	})

	plan, err := g.Resolve(context.Background(), root)

	require.NoError(t, err)
	assert.ElementsMatch(t, graph.Plan{
		{Namespace: redis, Type: domain.ServiceDep},
		{Namespace: steam, Type: domain.ToolDep},
	}, plan)
}

func TestGraph_ConstraintSelectorsOfOnePackageCoexist(
	t *testing.T,
) {
	ctx := context.Background()
	es := newTestStore(t)
	oldParent := domain.Namespace("github.com/user/old@v1")
	newParent := domain.Namespace("github.com/user/new@v1")
	pkgV1 := domain.Namespace("github.com/user/pkg@v1.*")
	pkgV2 := domain.Namespace("github.com/user/pkg@v2.*")

	manifests := map[domain.Namespace]*domain.Arrow{
		oldParent: arrowWithTools(oldParent, pkgV1),
		newParent: arrowWithTools(newParent, pkgV2),
	}
	g := newGraph(t, es, func(_ context.Context, n domain.Namespace) (*domain.Arrow, error) {
		if m, ok := manifests[n]; ok {
			return m, nil
		}
		return &domain.Arrow{Namespace: n}, nil
	})
	require.NoError(t, g.SyncDependencies(ctx, oldParent, manifests[oldParent]))
	require.NoError(t, g.SyncDependencies(ctx, newParent, manifests[newParent]))

	oldPlan, err := g.Resolve(ctx, oldParent)
	require.NoError(t, err)
	newPlan, err := g.Resolve(ctx, newParent)
	require.NoError(t, err)
	require.Len(t, oldPlan, 1)
	require.Len(t, newPlan, 1)
	assert.Equal(t, pkgV1, oldPlan[0].Namespace)
	assert.Equal(t, pkgV2, newPlan[0].Namespace)

	onV1, err := edgesTo(ctx, es, "github.com/user/pkg", "v1.*")
	require.NoError(t, err)
	require.Len(t, onV1, 1)
	assert.Equal(t, "github.com/user/old", onV1[0].FromNamespace)

	require.NoError(t, g.RemoveDependencies(ctx, pkgV1))

	onV2, err := edgesTo(ctx, es, "github.com/user/pkg", "v2.*")
	require.NoError(t, err)
	require.Len(t, onV2, 1, "forgetting pkg@v1.* must leave new -> pkg@v2.* alone")
	dependents, err := g.GetDependents(ctx, pkgV2)
	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{newParent}, dependents)
}

func TestSyncDependencies_AdvanceKeepsEdges(
	t *testing.T,
) {
	ctx := context.Background()
	es := newTestStore(t)
	parent := domain.Namespace("github.com/user/parent@stable")
	dep := domain.Namespace("github.com/user/dep@v1.*")
	tool := domain.Namespace("github.com/user/tool@stable")
	g := newGraph(t, es, nil)

	require.NoError(t, g.SyncDependencies(ctx, parent, arrowWithTools(parent, dep)))
	require.NoError(t, g.SyncDependencies(ctx, dep, arrowWithTools(dep, tool)))

	advanced := arrowWithTools(dep, tool)
	advanced.Resolved = domain.Resolved{Ref: "v1.4.0", Commit: "c2"}
	require.NoError(t, g.SyncDependencies(ctx, dep, advanced))
	require.NoError(t, g.SyncDependencies(ctx, dep, advanced))

	incoming, err := edgesTo(ctx, es, "github.com/user/dep", "v1.*")
	require.NoError(t, err)
	require.Len(t, incoming, 1, "the parent's edge onto the advanced row survives")
	assert.Equal(t, "stable", incoming[0].FromVersion)

	outgoing, err := edgesTo(ctx, es, "github.com/user/tool", "stable")
	require.NoError(t, err)
	require.Len(t, outgoing, 1, "the advanced row's own edge is written once")
	assert.Equal(t, "v1.*", outgoing[0].FromVersion)
}

func TestSyncDependencies_SetsEdges(
	t *testing.T,
) {
	es := newTestStore(t)
	ns := domain.Namespace("github.com/user/a@v1")
	depNs := domain.Namespace("github.com/user/b@v1")

	arrow := arrowWithTools(ns, depNs)
	g := newGraph(t, es, nil)

	err := g.SyncDependencies(context.Background(), ns, arrow)
	require.NoError(t, err)

	dependents, err := g.GetDependents(context.Background(), depNs)
	require.NoError(t, err)
	require.Len(t, dependents, 1)
	assert.Equal(t, ns.BareNamespace(), dependents[0].BareNamespace())
}

func TestRemoveDependencies_ClearsAllEdges(
	t *testing.T,
) {
	es := newTestStore(t)
	nsA := domain.Namespace("github.com/user/a@v1")
	nsB := domain.Namespace("github.com/user/b@v1")

	err := es.Save(context.Background(), "github.com/user/a", "v1", []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/a",
			FromVersion:   "v1",
			ToNamespace:   "github.com/user/b",
			ToVersion:     "v1",
			Constraint:    "",
			DepType:       "tool",
		},
	})
	require.NoError(t, err)

	g := newGraph(t, es, nil)
	err = g.RemoveDependencies(context.Background(), nsA)
	require.NoError(t, err)

	dependents, err := g.GetDependents(context.Background(), nsB)
	require.NoError(t, err)
	assert.Empty(t, dependents)
}

func TestRemoveDependencies_OtherRefsOfTheSameDepSurvive(
	t *testing.T,
) {
	es := newTestStore(t)
	ctx := context.Background()

	require.NoError(t, es.Save(ctx, "github.com/user/parent", "v1", []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/parent",
			FromVersion:   "v1",
			ToNamespace:   "github.com/user/dep",
			ToVersion:     "v2",
			DepType:       "tool",
		},
	}))
	require.NoError(t, es.Save(ctx, "github.com/user/legacy", "v1", []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/legacy",
			FromVersion:   "v1",
			ToNamespace:   "github.com/user/dep",
			ToVersion:     "v1",
			DepType:       "tool",
		},
	}))

	g := newGraph(t, es, nil)
	require.NoError(t, g.RemoveDependencies(ctx, domain.Namespace("github.com/user/dep@v1")))

	gone, err := edgesTo(ctx, es, "github.com/user/dep", "v1")
	require.NoError(t, err)
	assert.Empty(t, gone, "the edges pointing at the forgotten ref are gone")

	kept, err := edgesTo(ctx, es, "github.com/user/dep", "v2")
	require.NoError(t, err)
	require.Len(t, kept, 1, "parent -> dep@v2 must survive forgetting dep@v1")
	assert.Equal(t, "github.com/user/parent", kept[0].FromNamespace)

	dependents, err := g.GetDependents(ctx, "github.com/user/dep@v2")
	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{"github.com/user/parent@v1"}, dependents)
}

func TestRemoveDependencies_OtherRefsOfTheSameParentSurvive(
	t *testing.T,
) {
	es := newTestStore(t)
	ctx := context.Background()

	for _, ref := range []string{"v1", "v2"} {
		require.NoError(t, es.Save(ctx, "github.com/user/parent", ref, []store.DepEdgeRow{
			{
				FromNamespace: "github.com/user/parent",
				FromVersion:   ref,
				ToNamespace:   "github.com/user/dep",
				ToVersion:     ref,
				DepType:       "tool",
			},
		}))
	}

	g := newGraph(t, es, nil)
	require.NoError(t, g.RemoveDependencies(ctx, domain.Namespace("github.com/user/parent@v1")))

	kept, err := edgesTo(ctx, es, "github.com/user/dep", "v2")
	require.NoError(t, err)
	require.Len(t, kept, 1)
	assert.Equal(t, "v2", kept[0].FromVersion)
}

// ─── New ─────────────────────────────────────────────────────────────────────

func TestNew_Success(
	t *testing.T,
) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)

	g, err := graph.New(db, testOS, nil)
	require.NoError(t, err)
	require.NotNil(t, g)
}

func TestNew_StoreError(
	t *testing.T,
) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = graph.New(db, testOS, nil)
	require.Error(t, err)
}

// ─── RemoveDependencies error paths ──────────────────────────────────────────

func TestRemoveDependencies_DeleteFromError(
	t *testing.T,
) {
	boom := errors.New("delete from failed")
	g := newGraph(t, &errStore{deleteFromErr: boom}, nil)

	err := g.RemoveDependencies(context.Background(), domain.Namespace("github.com/user/pkg@v1"))

	assert.ErrorIs(t, err, boom)
}

func TestRemoveDependencies_DeleteToError(
	t *testing.T,
) {
	boom := errors.New("delete to failed")
	g := newGraph(t, &errStore{deleteToErr: boom}, nil)

	err := g.RemoveDependencies(context.Background(), domain.Namespace("github.com/user/pkg@v1"))

	assert.ErrorIs(t, err, boom)
}

func edgesTo(
	ctx context.Context,
	edges store.DepEdgeStore,
	namespace string,
	version string,
) ([]store.DepEdgeRow, error) {
	rows, err := edges.EdgesToBare(ctx, namespace)
	return slices.DeleteFunc(rows, func(row store.DepEdgeRow) bool { return row.ToVersion != version }), err
}
