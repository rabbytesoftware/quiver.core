package runtime_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestArrowRuntime_NeedsDependencies(
	t *testing.T,
) {
	names := []domain.Namespace{"github.com/u/java@v21"}
	tests := []struct {
		name    string
		pending *runtime.DepSyncInfo
		want    bool
	}{
		{name: "nothing changed"},
		{name: "nothing listed", pending: &runtime.DepSyncInfo{}},
		{name: "only some to take away", pending: &runtime.DepSyncInfo{RemovedDeps: names}},
		{name: "some to install", pending: &runtime.DepSyncInfo{AddedDeps: names}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, runtime.ArrowRuntime{PendingDepSync: tt.pending}.NeedsDependencies())
		})
	}
}
