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

const (
	pinned = domain.Namespace("github.com/u/pinned@stable")
	loose  = domain.Namespace("github.com/u/loose@stable")
	both   = domain.Namespace("github.com/u/both@stable")
	commit = domain.Namespace("github.com/u/commit@stable")
	beta   = domain.Namespace("github.com/u/pinned@beta")
)

func usesRow(
	row domain.Namespace,
	err error,
) func(context.Context, domain.Namespace) (domain.Namespace, error) {
	return func(context.Context, domain.Namespace) (domain.Namespace, error) {
		return row, err
	}
}

func graphOfDependents(
	t *testing.T,
	catalogued func(context.Context, domain.Namespace) (domain.Namespace, error),
) graph.Graph {
	t.Helper()
	declared := map[domain.Namespace][]domain.Namespace{
		pinned: {"github.com/u/java@v17"},
		loose:  {"github.com/u/java"},
		both:   {"github.com/u/java@v17", "github.com/u/java@v21"},
		commit: {"github.com/u/java@ABCDEF1"},
		beta:   {"github.com/u/steam@v1"},
	}
	g := graph.NewTestable(testOS, newTestStore(t), nil, catalogued)
	for parent, dependencies := range declared {
		require.NoError(t, g.SyncDependencies(context.Background(), parent, arrowWithTools(parent, dependencies...)))
	}
	require.NoError(t, g.SyncDependencies(context.Background(), pinned.WithRef("v1"), arrowWithTools(pinned, "github.com/u/steam@v1")))
	return g
}

func TestGetDependents(
	t *testing.T,
) {
	java21 := usesRow("github.com/u/java@v21", nil)
	tests := []struct {
		name string
		ns   domain.Namespace
		used func(context.Context, domain.Namespace) (domain.Namespace, error)
		want []domain.Namespace
	}{
		{name: "one of two versions an arrow needs", ns: "github.com/u/java@v17", used: java21, want: []domain.Namespace{pinned, both}},
		{name: "the version a need without one uses", ns: "github.com/u/java@v21", used: java21, want: []domain.Namespace{loose, both}},
		{name: "a commit in another case", ns: "github.com/u/java@abcdef1", used: java21, want: []domain.Namespace{commit}},
		{name: "a version nobody names or uses", ns: "github.com/u/java@v8", used: java21, want: []domain.Namespace{}},
		{name: "no version in use yet", ns: "github.com/u/java@v8", used: noneCatalogued, want: []domain.Namespace{loose}},
		{name: "any version, each arrow once", ns: "github.com/u/java", used: java21, want: []domain.Namespace{pinned, loose, both, commit}},
		{name: "another repository", ns: "github.com/u/none@v17", used: java21, want: []domain.Namespace{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := graphOfDependents(t, tt.used).GetDependents(context.Background(), tt.ns)

			require.NoError(t, err)
			assert.ElementsMatch(t, tt.want, got)
		})
	}
}

func TestGetDependents_VersionInUseThatCannotBeRead_KeepsItsCause(
	t *testing.T,
) {
	locked := errors.New("database is locked")

	_, err := graphOfDependents(t, usesRow("", locked)).GetDependents(context.Background(), "github.com/u/java@v17")

	assert.ErrorIs(t, err, locked)
}

func TestHasDependents(
	t *testing.T,
) {
	tests := []struct {
		name    string
		ns      domain.Namespace
		exclude domain.Namespace
		want    bool
	}{
		{name: "needed", ns: "github.com/u/steam@v1", want: true},
		{name: "another version is needed", ns: "github.com/u/steam@v2"},
		{name: "needed by another version of the one left out", ns: "github.com/u/steam@v1", exclude: beta, want: true},
		{name: "needed only by the arrow left out", ns: "github.com/u/steam@v1", exclude: beta.BareNamespace()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := graphOfDependents(t, noneCatalogued).HasDependents(context.Background(), tt.ns, tt.exclude)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDependents_StoreFailure_KeepsItsCause(
	t *testing.T,
) {
	full := errors.New("disk full")
	g := newGraph(t, &errStore{edgesToBareErr: full}, nil)

	_, getErr := g.GetDependents(context.Background(), "github.com/u/java@v17")
	_, hasErr := g.HasDependents(context.Background(), "github.com/u/java@v17", "")

	require.ErrorIs(t, getErr, full)
	assert.ErrorIs(t, hasErr, full)
}
