package graph_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestDeclared(
	t *testing.T,
) {
	tests := []struct {
		name    string
		targets map[domain.OS]domain.Target
		want    []domain.Namespace
	}{
		{
			name: "tools before services, each as the row it installs",
			targets: map[domain.OS]domain.Target{testOS: {
				Tools: []domain.DependencyEdge{
					{Namespace: "github.com/u/java", Constraint: "v17"},
					{Namespace: "github.com/u/steam@stable"},
				},
				Services: []domain.DependencyEdge{{Namespace: "github.com/u/redis"}},
			}},
			want: []domain.Namespace{"github.com/u/java@v17", "github.com/u/steam@stable", "github.com/u/redis"},
		},
		{
			name: "the same row twice",
			targets: map[domain.OS]domain.Target{testOS: {
				Tools:    []domain.DependencyEdge{{Namespace: "github.com/u/redis@stable"}},
				Services: []domain.DependencyEdge{{Namespace: "github.com/u/redis@stable"}},
			}},
			want: []domain.Namespace{"github.com/u/redis@stable"},
		},
		{
			name: "two versions of one repository",
			targets: map[domain.OS]domain.Target{testOS: {
				Tools: []domain.DependencyEdge{{Namespace: "github.com/u/java@v17"}, {Namespace: "github.com/u/java@v21"}},
			}},
			want: []domain.Namespace{"github.com/u/java@v17", "github.com/u/java@v21"},
		},
		{
			name: "only on another system",
			targets: map[domain.OS]domain.Target{domain.OSWindowsAMD64: {
				Tools: []domain.DependencyEdge{{Namespace: "github.com/u/java@v17"}},
			}},
			want: []domain.Namespace{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := newGraph(t, newTestStore(t), nil).Declared(&domain.Arrow{Targets: tt.targets})

			assert.Equal(t, tt.want, got)
		})
	}
}
