package graph_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func service(
	ns domain.Namespace,
	constraint string,
) domain.DependencyEdge {
	return domain.DependencyEdge{Namespace: ns, Constraint: constraint, Type: domain.ServiceDep}
}

func TestServices_AsTheManifestOrdersThem(
	t *testing.T,
) {
	shop := &domain.Arrow{Targets: map[domain.OS]domain.Target{
		testOS: {
			Tools: []domain.DependencyEdge{{Namespace: "github.com/acme/node@v22", Type: domain.ToolDep}},
			Services: []domain.DependencyEdge{
				service("github.com/acme/search", ""),
				service("github.com/acme/database", "^2"),
				service("github.com/acme/cache@stable", ""),
				service("github.com/acme/search", ""),
			},
		},
		domain.OSLinuxAMD64: {Services: []domain.DependencyEdge{service("github.com/acme/linux-only", "")}},
	}}
	g := newGraph(t, newTestStore(t), func(context.Context, domain.Namespace) (*domain.Arrow, error) { return shop, nil })

	services, err := g.Services(t.Context(), "github.com/acme/shop@stable")

	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{
		"github.com/acme/search", "github.com/acme/database@^2", "github.com/acme/cache@stable",
	}, services)
}

func TestServices_ManifestUnreadable(
	t *testing.T,
) {
	unreadable := errors.New("vault")
	g := newGraph(t, newTestStore(t), func(context.Context, domain.Namespace) (*domain.Arrow, error) { return nil, unreadable })

	_, err := g.Services(t.Context(), "github.com/acme/shop@stable")

	require.ErrorIs(t, err, unreadable)
}

func TestServiceDependents_NameThisVersionOrNone(
	t *testing.T,
) {
	g := newGraph(t, newTestStore(t), nil)
	serving := func(database domain.Namespace) domain.Target {
		return domain.Target{Services: []domain.DependencyEdge{service(database, "")}}
	}
	dependents := map[domain.Namespace]domain.Target{
		"github.com/acme/any@v1":     serving("github.com/acme/database"),
		"github.com/acme/other@v1":   serving("github.com/acme/database@v2"),
		"github.com/acme/same@v1":    serving("github.com/acme/database@ABC123"),
		"github.com/acme/toolish@v1": {Tools: []domain.DependencyEdge{{Namespace: "github.com/acme/database@abc123"}}},
	}
	var failed error
	for ns, target := range dependents {
		failed = errors.Join(failed, g.SyncDependencies(t.Context(), ns, &domain.Arrow{Targets: map[domain.OS]domain.Target{testOS: target}}))
	}
	require.NoError(t, failed)

	got, err := g.ServiceDependents(t.Context(), "github.com/acme/database@abc123")

	require.NoError(t, err)
	assert.ElementsMatch(t, []domain.Namespace{"github.com/acme/any@v1", "github.com/acme/same@v1"}, got)
}

func TestServiceDependents_StoreUnreadable(
	t *testing.T,
) {
	unreadable := errors.New("disk")
	g := newGraph(t, &errStore{edgesToBareErr: unreadable}, nil)

	_, err := g.ServiceDependents(t.Context(), "github.com/acme/database@v1")

	require.ErrorIs(t, err, unreadable)
}

func TestServiceDependents_NamedByConstraint(
	t *testing.T,
) {
	g := newGraph(t, newTestStore(t), nil)
	target := domain.Target{Services: []domain.DependencyEdge{service("github.com/acme/database", "^2")}}
	require.NoError(t, g.SyncDependencies(t.Context(), "github.com/acme/shop@v1", &domain.Arrow{Targets: map[domain.OS]domain.Target{testOS: target}}))

	got, err := g.ServiceDependents(t.Context(), "github.com/acme/database@^2")

	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{"github.com/acme/shop@v1"}, got)
}
