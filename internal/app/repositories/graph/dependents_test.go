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

func graphOfDependents(
	t *testing.T,
) graph.Graph {
	t.Helper()
	declared := map[domain.Namespace][]domain.Namespace{
		pinned: {"github.com/u/java@v17"},
		loose:  {"github.com/u/java"},
		both:   {"github.com/u/java@v17", "github.com/u/java@v21"},
		commit: {"github.com/u/java@ABCDEF1"},
		beta:   {"github.com/u/steam@v1"},
	}
	g := newGraph(t, newTestStore(t), nil)
	for parent, dependencies := range declared {
		require.NoError(t, g.SyncDependencies(context.Background(), parent, arrowWithTools(parent, dependencies...)))
	}
	return g
}

func TestGetDependents(
	t *testing.T,
) {
	tests := []struct {
		name string
		ns   domain.Namespace
		want []domain.Namespace
	}{
		{name: "one of two versions an arrow needs", ns: "github.com/u/java@v17", want: []domain.Namespace{pinned, loose, both}},
		{name: "a commit in another case", ns: "github.com/u/java@abcdef1", want: []domain.Namespace{loose, commit}},
		{name: "a version only a need without one covers", ns: "github.com/u/java@v8", want: []domain.Namespace{loose}},
		{name: "a version nobody needs", ns: "github.com/u/steam@v2", want: []domain.Namespace{}},
		{name: "any version, each arrow once", ns: "github.com/u/java", want: []domain.Namespace{pinned, loose, both, commit}},
		{name: "another repository", ns: "github.com/u/none@v17", want: []domain.Namespace{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := graphOfDependents(t).GetDependents(context.Background(), tt.ns)

			require.NoError(t, err)
			assert.ElementsMatch(t, tt.want, got)
		})
	}
}

func TestGetVersionDependents(
	t *testing.T,
) {
	tests := []struct {
		name string
		ns   domain.Namespace
		want []domain.Namespace
	}{
		{name: "only who names it", ns: "github.com/u/java@v17", want: []domain.Namespace{pinned, both}},
		{name: "a commit in another case", ns: "github.com/u/java@abcdef1", want: []domain.Namespace{commit}},
		{name: "a version only a need without one covers", ns: "github.com/u/java@v8", want: []domain.Namespace{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := graphOfDependents(t).GetVersionDependents(context.Background(), tt.ns)

			require.NoError(t, err)
			assert.ElementsMatch(t, tt.want, got)
		})
	}
}

func TestDependents_StoreFailure_KeepsItsCause(
	t *testing.T,
) {
	full := errors.New("disk full")
	g := newGraph(t, &errStore{edgesToBareErr: full}, nil)

	_, anyErr := g.GetDependents(context.Background(), "github.com/u/java@v17")
	_, versionErr := g.GetVersionDependents(context.Background(), "github.com/u/java@v17")

	assert.ErrorIs(t, anyErr, full)
	assert.ErrorIs(t, versionErr, full)
}
