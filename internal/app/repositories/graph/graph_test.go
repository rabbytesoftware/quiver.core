package graph_test

import (
	"context"
	"errors"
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
	saveErr             error
	deleteFromErr       error
	deleteToErr         error
	hasDependentsErr    error
	edgesToBareErr      error
	placementErr        error
	hasDependentsResult bool
}

func (e *errStore) Save(_ context.Context, _, _ string, _ []store.DepEdgeRow) error {
	return e.saveErr
}
func (e *errStore) DeleteFrom(_ context.Context, _, _ string) error { return e.deleteFromErr }
func (e *errStore) DeleteTo(_ context.Context, _, _ string) error   { return e.deleteToErr }
func (e *errStore) ByDependency(_ context.Context, _, _ string) ([]store.DepEdgeRow, error) {
	return nil, nil
}

func (e *errStore) EdgesTo(_ context.Context, _, _ string) ([]store.DepEdgeRow, error) {
	return nil, e.edgesToBareErr
}

func (e *errStore) HasAnyDependents(_ context.Context, _, _, _ string) (bool, error) {
	return e.hasDependentsResult, e.hasDependentsErr
}

func (e *errStore) PlaceExtension(_ context.Context, _, _ domain.Namespace) error {
	return e.placementErr
}

func (e *errStore) ReleaseExtension(_ context.Context, _ domain.Namespace) error {
	return e.placementErr
}

func (e *errStore) ParentOf(_ context.Context, _ domain.Namespace) (domain.Namespace, bool, error) {
	return "", false, e.placementErr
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

func TestResolve_NoDeps(t *testing.T) {
	ns := domain.Namespace("github.com/user/pkg@v1")
	resolveManifest := func(_ context.Context, n domain.Namespace) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: n}, nil
	}

	g := newGraph(t, newTestStore(t), resolveManifest)
	plan, err := g.Resolve(context.Background(), ns)
	require.NoError(t, err)
	assert.Empty(t, plan)
}

func TestResolve_WithToolDep(t *testing.T) {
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

func TestResolve_WithServiceDep(t *testing.T) {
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

func TestResolve_ManifestError(t *testing.T) {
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

// A dependency's identity is the selector its dependent declared, never the
// ref that selector resolves to today: the row it installs follows the
// selector for its whole life.
func TestResolve_DependencyIdentityIsTheDeclaredSelector(t *testing.T) {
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

// Two identities of one package are two dependencies: each keeps its own
// type, and another version of the root itself is a dependency like any other.
func TestResolve_TypesAndRootAreKeyedByIdentity(t *testing.T) {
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

// Two constraint selectors of one package are two rows: each dependent
// resolves to its own, the edges name each selector, and forgetting one
// leaves the other depended on.
func TestGraph_ConstraintSelectorsOfOnePackageCoexist(t *testing.T) {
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

	onV1, err := es.ByDependency(ctx, "github.com/user/pkg", "v1.*")
	require.NoError(t, err)
	require.Len(t, onV1, 1)
	assert.Equal(t, "github.com/user/old", onV1[0].FromNamespace)

	require.NoError(t, g.RemoveDependencies(ctx, pkgV1))

	onV2, err := es.ByDependency(ctx, "github.com/user/pkg", "v2.*")
	require.NoError(t, err)
	require.Len(t, onV2, 1, "forgetting pkg@v1.* must leave new -> pkg@v2.* alone")
	hasDeps, err := g.HasDependents(ctx, pkgV2, "")
	require.NoError(t, err)
	assert.True(t, hasDeps)
}

// An advance moves a row in place, so re-syncing its edges must be idempotent
// and must never touch the edges other rows have pointing at it.
func TestSyncDependencies_AdvanceKeepsEdges(t *testing.T) {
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

	incoming, err := es.ByDependency(ctx, "github.com/user/dep", "v1.*")
	require.NoError(t, err)
	require.Len(t, incoming, 1, "the parent's edge onto the advanced row survives")
	assert.Equal(t, "stable", incoming[0].FromVersion)

	outgoing, err := es.ByDependency(ctx, "github.com/user/tool", "stable")
	require.NoError(t, err)
	require.Len(t, outgoing, 1, "the advanced row's own edge is written once")
	assert.Equal(t, "v1.*", outgoing[0].FromVersion)
}

func TestUnplan_ReversesOrder(t *testing.T) {
	ns := domain.Namespace("github.com/user/pkg@v1")
	depA := domain.Namespace("github.com/user/depA@v1")
	depB := domain.Namespace("github.com/user/depB@v1")

	resolveManifest := func(_ context.Context, n domain.Namespace) (*domain.Arrow, error) {
		switch n.BareNamespace() {
		case ns.BareNamespace():
			return arrowWithTools(n, depA, depB), nil
		default:
			return &domain.Arrow{Namespace: n}, nil
		}
	}

	g := newGraph(t, newTestStore(t), resolveManifest)
	plan, err := g.Resolve(context.Background(), ns)
	require.NoError(t, err)

	unplan, err := g.Unplan(context.Background(), ns)
	require.NoError(t, err)

	require.Len(t, unplan, len(plan))
	for i, j := 0, len(plan)-1; i <= j; i, j = i+1, j-1 {
		assert.Equal(t, plan[i].Namespace, unplan[j].Namespace)
		assert.Equal(t, plan[j].Namespace, unplan[i].Namespace)
	}
}

func TestHasDependents_True(t *testing.T) {
	es := newTestStore(t)
	// Seed a row manually: parent → dep
	err := es.Save(context.Background(), "github.com/user/parent", "v1", []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/parent",
			FromVersion:   "v1",
			ToNamespace:   "github.com/user/dep",
			ToVersion:     "v1",
			Constraint:    "",
			DepType:       "tool",
		},
	})
	require.NoError(t, err)

	g := newGraph(t, es, nil)
	has, err := g.HasDependents(context.Background(), domain.Namespace("github.com/user/dep@v1"), domain.Namespace(""))
	require.NoError(t, err)
	assert.True(t, has)
}

func TestHasDependents_False(t *testing.T) {
	g := newGraph(t, newTestStore(t), nil)
	has, err := g.HasDependents(context.Background(), domain.Namespace("github.com/user/nobody@v1"), domain.Namespace(""))
	require.NoError(t, err)
	assert.False(t, has)
}

func TestOrphans_NoOrphans(t *testing.T) {
	ns := domain.Namespace("github.com/user/pkg@v1")
	depNs := domain.Namespace("github.com/user/dep@v1")

	es := newTestStore(t)
	// dep has another parent (not pkg) → not an orphan
	err := es.Save(context.Background(), "github.com/user/other", "v1", []store.DepEdgeRow{
		{
			FromNamespace: "github.com/user/other",
			FromVersion:   "v1",
			ToNamespace:   "github.com/user/dep",
			ToVersion:     "v1",
			Constraint:    "",
			DepType:       "tool",
		},
	})
	require.NoError(t, err)

	resolveManifest := func(_ context.Context, n domain.Namespace) (*domain.Arrow, error) {
		if n.BareNamespace() == ns.BareNamespace() {
			return arrowWithTools(n, depNs), nil
		}
		return &domain.Arrow{Namespace: n}, nil
	}

	g := newGraph(t, es, resolveManifest)
	orphans, err := g.Orphans(context.Background(), ns)
	require.NoError(t, err)
	assert.Empty(t, orphans)
}

func TestOrphans_WithOrphans(t *testing.T) {
	ns := domain.Namespace("github.com/user/pkg@v1")
	depNs := domain.Namespace("github.com/user/dep@v1")

	resolveManifest := func(_ context.Context, n domain.Namespace) (*domain.Arrow, error) {
		if n.BareNamespace() == ns.BareNamespace() {
			return arrowWithTools(n, depNs), nil
		}
		return &domain.Arrow{Namespace: n}, nil
	}

	// No other parents for dep → orphan
	g := newGraph(t, newTestStore(t), resolveManifest)
	orphans, err := g.Orphans(context.Background(), ns)
	require.NoError(t, err)
	assert.Len(t, orphans, 1)
	assert.Equal(t, depNs.BareNamespace(), orphans[0].BareNamespace())
}

func TestGetDependents_ReturnsCorrectCallers(t *testing.T) {
	es := newTestStore(t)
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
	dependents, err := g.GetDependents(context.Background(), domain.Namespace("github.com/user/b@v1"))
	require.NoError(t, err)
	require.Len(t, dependents, 1)
	assert.Equal(t, domain.Namespace("github.com/user/a").BareNamespace(), dependents[0].BareNamespace())
}

func TestGetDependents_Empty(t *testing.T) {
	g := newGraph(t, newTestStore(t), nil)
	dependents, err := g.GetDependents(context.Background(), domain.Namespace("github.com/user/nobody@v1"))
	require.NoError(t, err)
	assert.Empty(t, dependents)
}

func TestSyncDependencies_SetsEdges(t *testing.T) {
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

func TestRemoveDependencies_ClearsAllEdges(t *testing.T) {
	es := newTestStore(t)
	nsA := domain.Namespace("github.com/user/a@v1")
	nsB := domain.Namespace("github.com/user/b@v1")

	// A depends on B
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

	// A no longer appears as a dependent of B
	dependents, err := g.GetDependents(context.Background(), nsB)
	require.NoError(t, err)
	assert.Empty(t, dependents)
}

// namespace@ref is the primary identity: two refs of one namespace are two
// arrows, and forgetting one must leave the other's edges alone. Deleting every
// incoming edge by bare namespace left the surviving ref looking unneeded, and
// it could then be removed out from under a parent that still declared it.
func TestRemoveDependencies_OtherRefsOfTheSameDepSurvive(t *testing.T) {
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

	gone, err := es.ByDependency(ctx, "github.com/user/dep", "v1")
	require.NoError(t, err)
	assert.Empty(t, gone, "the edges pointing at the forgotten ref are gone")

	kept, err := es.ByDependency(ctx, "github.com/user/dep", "v2")
	require.NoError(t, err)
	require.Len(t, kept, 1, "parent -> dep@v2 must survive forgetting dep@v1")
	assert.Equal(t, "github.com/user/parent", kept[0].FromNamespace)

	// The consequence the lost edge had: dep@v2 would have looked unneeded and
	// could then be removed while parent still declared it.
	hasDeps, err := g.HasDependents(ctx, domain.Namespace("github.com/user/dep@v2"), domain.Namespace(""))
	require.NoError(t, err)
	assert.True(t, hasDeps, "dep@v2 is still depended on and must not look removable")
}

// The other half is scoped the same way: an arrow's own declarations belong to
// the ref that declared them.
func TestRemoveDependencies_OtherRefsOfTheSameParentSurvive(t *testing.T) {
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

	kept, err := es.ByDependency(ctx, "github.com/user/dep", "v2")
	require.NoError(t, err)
	require.Len(t, kept, 1)
	assert.Equal(t, "v2", kept[0].FromVersion)
}

func TestDiffDeps_AddedRemoved(t *testing.T) {
	g := newGraph(t, newTestStore(t), nil)
	depA := domain.Namespace("github.com/user/depA@v1")
	depB := domain.Namespace("github.com/user/depB@v1")

	oldArrow := arrowWithTools(domain.Namespace("github.com/user/pkg@v1"), depA)
	newArrow := arrowWithTools(domain.Namespace("github.com/user/pkg@v1"), depB)

	diff := g.DiffDeps(oldArrow, newArrow)
	require.Len(t, diff.Added, 1)
	require.Len(t, diff.Removed, 1)
	assert.Equal(t, depB.BareNamespace(), diff.Added[0].Namespace.BareNamespace())
	assert.Equal(t, depA.BareNamespace(), diff.Removed[0].Namespace.BareNamespace())
}

func TestDiffDeps_ConstraintChanged(t *testing.T) {
	g := newGraph(t, newTestStore(t), nil)
	depNs := domain.Namespace("github.com/user/dep")

	oldArrow := &domain.Arrow{
		Namespace: domain.Namespace("github.com/user/pkg@v1"),
		Targets: map[domain.OS]domain.Target{
			testOS: {Tools: []domain.DependencyEdge{{Namespace: depNs, Constraint: "^v1"}}},
		},
	}
	newArrow := &domain.Arrow{
		Namespace: domain.Namespace("github.com/user/pkg@v1"),
		Targets: map[domain.OS]domain.Target{
			testOS: {Tools: []domain.DependencyEdge{{Namespace: depNs, Constraint: "^v2"}}},
		},
	}

	diff := g.DiffDeps(oldArrow, newArrow)
	assert.Empty(t, diff.Added)
	assert.Empty(t, diff.Removed)
	require.Len(t, diff.Constrained, 1)
	assert.Equal(t, "^v1", diff.Constrained[0].OldConstraint)
	assert.Equal(t, "^v2", diff.Constrained[0].NewConstraint)
}

func TestDiffDeps_NilArrows(t *testing.T) {
	g := newGraph(t, newTestStore(t), nil)
	diff := g.DiffDeps(nil, nil)
	assert.Empty(t, diff.Added)
	assert.Empty(t, diff.Removed)
	assert.Empty(t, diff.Constrained)
}

// ─── New ─────────────────────────────────────────────────────────────────────

func TestNew_Success(t *testing.T) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)

	g, err := graph.New(db, testOS, nil)
	require.NoError(t, err)
	require.NotNil(t, g)
}

func TestNew_StoreError(t *testing.T) {
	db, err := adapterSQLite.OpenDB(":memory:")
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = graph.New(db, testOS, nil)
	require.Error(t, err)
}

// ─── Unplan: resolve error ────────────────────────────────────────────────────

func TestUnplan_ResolveError(t *testing.T) {
	resolveManifest := func(_ context.Context, _ domain.Namespace) (*domain.Arrow, error) {
		return nil, errors.New("manifest error")
	}
	g := newGraph(t, newTestStore(t), resolveManifest)
	_, err := g.Unplan(context.Background(), domain.Namespace("github.com/user/pkg@v1"))
	require.Error(t, err)
}

// ─── Orphans: HasDependents error ────────────────────────────────────────────

func TestOrphans_HasDependentsError(t *testing.T) {
	ns := domain.Namespace("github.com/user/pkg@v1")
	depNs := domain.Namespace("github.com/user/dep@v1")

	resolveManifest := func(_ context.Context, n domain.Namespace) (*domain.Arrow, error) {
		if n.BareNamespace() == ns.BareNamespace() {
			return arrowWithTools(n, depNs), nil
		}
		return &domain.Arrow{Namespace: n}, nil
	}

	es := &errStore{hasDependentsErr: errors.New("db error")}
	g := graph.NewTestable(testOS, es, resolveManifest)
	_, err := g.Orphans(context.Background(), ns)
	require.Error(t, err)
}

// ─── GetDependents: EdgesToBare error ────────────────────────────────────────

func TestGetDependents_EdgesToBareError(t *testing.T) {
	es := &errStore{edgesToBareErr: errors.New("db error")}
	g := graph.NewTestable(testOS, es, nil)
	_, err := g.GetDependents(
		context.Background(),
		domain.Namespace("github.com/user/dep@v1"),
	)
	require.Error(t, err)
}

// ─── RemoveDependencies error paths ──────────────────────────────────────────

func TestRemoveDependencies_DeleteFromError(t *testing.T) {
	boom := errors.New("delete from failed")
	g := newGraph(t, &errStore{deleteFromErr: boom}, nil)

	err := g.RemoveDependencies(context.Background(), domain.Namespace("github.com/user/pkg@v1"))

	assert.ErrorIs(t, err, boom)
}

func TestRemoveDependencies_DeleteToError(t *testing.T) {
	boom := errors.New("delete to failed")
	g := newGraph(t, &errStore{deleteToErr: boom}, nil)

	err := g.RemoveDependencies(context.Background(), domain.Namespace("github.com/user/pkg@v1"))

	assert.ErrorIs(t, err, boom)
}

func TestPlacements_HoldTheParent(
	t *testing.T,
) {
	const (
		extension = domain.Namespace("github.com/user/theme@stable")
		parent    = domain.Namespace("github.com/user/app@stable")
	)
	ctx := context.Background()
	arrow := &domain.Arrow{
		Extending: domain.Extending{Extends: &domain.Extends{Arrow: parent.BareNamespace(), Type: "theme"}},
		Targets: map[domain.OS]domain.Target{testOS: {Tools: []domain.DependencyEdge{
			{Namespace: parent.BareNamespace(), Type: domain.ToolDep},
			{Namespace: "github.com/user/tool", Type: domain.ToolDep},
		}}},
	}
	g := newGraph(t, newTestStore(t), func(context.Context, domain.Namespace) (*domain.Arrow, error) { return arrow, nil })

	require.NoError(t, g.PlaceExtension(ctx, extension, parent))
	require.NoError(t, g.SyncDependencies(ctx, extension, arrow))

	dependents, err := g.GetDependents(ctx, parent)
	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{extension}, dependents)
	placedIn, isPlaced, err := g.ParentOf(ctx, extension)
	require.NoError(t, err)
	assert.True(t, isPlaced)
	assert.Equal(t, parent, placedIn)

	require.NoError(t, g.SyncDependencies(ctx, "github.com/user/other@v1", &domain.Arrow{Targets: map[domain.OS]domain.Target{
		testOS: {Tools: []domain.DependencyEdge{{Namespace: parent, Type: domain.ToolDep}}},
	}}))
	extensions, err := g.ExtensionsOf(ctx, parent)
	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{extension}, extensions)
	require.NoError(t, g.RemoveDependencies(ctx, "github.com/user/other@v1"))

	require.NoError(t, g.ReleaseExtension(ctx, extension))
	has, err := g.HasDependents(ctx, parent, "")
	require.NoError(t, err)
	assert.False(t, has)
}

func TestPlacements_StoreErrors(
	t *testing.T,
) {
	boom := errors.New("disk")
	ctx := context.Background()
	g := graph.NewTestable(testOS, &errStore{placementErr: boom, edgesToBareErr: boom}, nil)
	_, err := g.ExtensionsOf(ctx, "a/b/c@v1")
	require.ErrorIs(t, err, boom)

	_, _, err = g.ParentOf(ctx, "a/b/c@v1")

	assert.ErrorIs(t, err, boom)
	assert.ErrorIs(t, g.PlaceExtension(ctx, "a/b/c@v1", "a/b/d@v1"), boom)
	assert.ErrorIs(t, g.ReleaseExtension(ctx, "a/b/c@v1"), boom)
}

func TestDependentsNaming_OnlyThatRow(
	t *testing.T,
) {
	const needed = domain.Namespace("github.com/user/needed")
	g := newGraph(t, newTestStore(t), nil)
	for dependent, need := range map[domain.Namespace]domain.Namespace{
		"github.com/user/channel@v1": needed.WithRef("stable"),
		"github.com/user/other@v1":   needed.WithRef("v1.*"),
		"github.com/user/commit@v1":  needed.WithRef("ABCDEF1"),
		"github.com/user/anyone@v1":  needed,
	} {
		require.NoError(t, g.SyncDependencies(t.Context(), dependent, arrowWithTools(dependent, need)))
	}
	require.NoError(t, g.PlaceExtension(t.Context(), "github.com/user/theme@v1", needed.WithRef("stable")))
	testCases := []struct {
		name string
		row  domain.Namespace
		want []domain.Namespace
	}{
		{name: "its needs and its extensions", row: needed.WithRef("stable"), want: []domain.Namespace{"github.com/user/channel@v1", "github.com/user/theme@v1"}},
		{name: "a commit in another case", row: needed.WithRef("abcdef1"), want: []domain.Namespace{"github.com/user/commit@v1"}},
		{name: "needs without a version", row: needed, want: []domain.Namespace{"github.com/user/anyone@v1"}},
		{name: "a version nobody names", row: needed.WithRef("v1.2.0")},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			dependents, err := g.DependentsNaming(t.Context(), tc.row)

			require.NoError(t, err)
			assert.ElementsMatch(t, tc.want, dependents)
		})
	}
}

func TestDependentsNaming_TheEdgesCannotBeRead(
	t *testing.T,
) {
	boom := errors.New("boom")

	_, err := newGraph(t, &errStore{edgesToBareErr: boom}, nil).DependentsNaming(t.Context(), "github.com/user/needed@v1")

	require.ErrorIs(t, err, boom)
}
