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

func graphOf(
	t *testing.T,
	declared map[domain.Namespace]domain.Namespace,
) graph.Graph {
	t.Helper()
	g := newGraph(t, newTestStore(t), nil)
	for parent, dependency := range declared {
		require.NoError(t, g.SyncDependencies(context.Background(), parent, arrowWithTools(parent, dependency)))
	}
	return g
}

func TestVersionDependents(
	t *testing.T,
) {
	const (
		pinned = domain.Namespace("github.com/u/pinned@stable")
		loose  = domain.Namespace("github.com/u/loose@stable")
		other  = domain.Namespace("github.com/u/other@stable")
		commit = domain.Namespace("github.com/u/commit@stable")
	)
	declared := map[domain.Namespace]domain.Namespace{
		pinned: "github.com/u/java@v17",
		loose:  "github.com/u/java",
		other:  "github.com/u/java@v21",
		commit: "github.com/u/java@ABCDEF1",
	}
	tests := []struct {
		name string
		ns   domain.Namespace
		want []domain.Namespace
	}{
		{name: "this version and any version", ns: "github.com/u/java@v17", want: []domain.Namespace{pinned, loose}},
		{name: "a commit in another case", ns: "github.com/u/java@abcdef1", want: []domain.Namespace{commit, loose}},
		{name: "any version alone", ns: "github.com/u/java@v8", want: []domain.Namespace{loose}},
		{name: "another repository", ns: "github.com/u/steam@v17", want: []domain.Namespace{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := graphOf(t, declared).VersionDependents(context.Background(), tt.ns)

			require.NoError(t, err)
			assert.ElementsMatch(t, tt.want, got)
		})
	}
}

func TestVersionDependents_StoreFailure_KeepsItsCause(
	t *testing.T,
) {
	full := errors.New("disk full")

	_, err := newGraph(t, &errStore{edgesToBareErr: full}, nil).VersionDependents(context.Background(), "github.com/u/java@v17")

	assert.ErrorIs(t, err, full)
}
