package runtime_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestDepSyncInfo(
	t *testing.T,
) {
	const (
		java  = domain.Namespace("github.com/u/java@v21")
		redis = domain.Namespace("github.com/u/redis@stable")
		steam = domain.Namespace("github.com/u/steam@stable")
		wine  = domain.Namespace("github.com/u/wine@stable")
	)
	tests := []struct {
		name   string
		info   runtime.DepSyncInfo
		all    []domain.Namespace
		unkept []domain.Namespace
	}{
		{name: "nothing", all: []domain.Namespace{}, unkept: []domain.Namespace{}},
		{
			name: "each list has one",
			info: runtime.DepSyncInfo{
				AddedDeps:   []domain.Namespace{wine},
				RemovedDeps: []domain.Namespace{steam},
				LeftDeps:    []domain.Namespace{redis},
				KeptDeps:    []domain.Namespace{java},
			},
			all:    []domain.Namespace{java, redis, steam, wine},
			unkept: []domain.Namespace{redis, steam, wine},
		},
		{
			name: "one in several lists",
			info: runtime.DepSyncInfo{
				AddedDeps:   []domain.Namespace{java, redis},
				RemovedDeps: []domain.Namespace{redis},
				KeptDeps:    []domain.Namespace{java},
			},
			all:    []domain.Namespace{java, redis},
			unkept: []domain.Namespace{redis},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.ElementsMatch(t, tt.all, tt.info.All())
			assert.ElementsMatch(t, tt.unkept, tt.info.Unkept())
		})
	}
}
