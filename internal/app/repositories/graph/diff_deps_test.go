package graph_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestDiffDeps(
	t *testing.T,
) {
	const (
		java17 = domain.Namespace("github.com/u/java@v17")
		java21 = domain.Namespace("github.com/u/java@v21")
		java25 = domain.Namespace("github.com/u/java@v25")
		steam  = domain.Namespace("github.com/u/steam@stable")
	)
	none := []domain.Namespace{}
	tests := []struct {
		name    string
		current *domain.Arrow
		next    *domain.Arrow
		want    models.DepDiff
	}{
		{
			name:    "the same ones in another order",
			current: arrowWithTools("", java17, steam),
			next:    arrowWithTools("", steam, java17),
			want:    models.DepDiff{Added: none, Removed: none, Constrained: []models.ConstrainedDep{}},
		},
		{
			name:    "another repository",
			current: arrowWithTools("", java17),
			next:    arrowWithTools("", steam),
			want: models.DepDiff{
				Added:       []domain.Namespace{steam},
				Removed:     []domain.Namespace{java17},
				Constrained: []models.ConstrainedDep{},
			},
		},
		{
			name:    "only the version",
			current: arrowWithTools("", java17, steam),
			next:    arrowWithTools("", java21, steam),
			want: models.DepDiff{
				Added:       []domain.Namespace{java21},
				Removed:     []domain.Namespace{java17},
				Constrained: []models.ConstrainedDep{{Namespace: "github.com/u/java", OldConstraint: "v17", NewConstraint: "v21"}},
			},
		},
		{
			name:    "a second version beside the first",
			current: arrowWithTools("", java17),
			next:    arrowWithTools("", java17, java21),
			want:    models.DepDiff{Added: []domain.Namespace{java21}, Removed: none, Constrained: []models.ConstrainedDep{}},
		},
		{
			name:    "one of two versions",
			current: arrowWithTools("", java17, java21),
			next:    arrowWithTools("", java21, java25),
			want: models.DepDiff{
				Added:       []domain.Namespace{java25},
				Removed:     []domain.Namespace{java17},
				Constrained: []models.ConstrainedDep{{Namespace: "github.com/u/java", OldConstraint: "v17", NewConstraint: "v25"}},
			},
		},
		{
			name: "no manifests",
			want: models.DepDiff{Added: none, Removed: none, Constrained: []models.ConstrainedDep{}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, newGraph(t, newTestStore(t), nil).DiffDeps(tt.current, tt.next))
		})
	}
}
