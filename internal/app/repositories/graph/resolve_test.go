package graph_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/graph"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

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

func declaring(
	root domain.Namespace,
	edges ...domain.DependencyEdge,
) func(context.Context, domain.Namespace) (*domain.Arrow, error) {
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

func declared(
	ns string,
) domain.DependencyEdge {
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
