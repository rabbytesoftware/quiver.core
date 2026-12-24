package runtime_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestArrowRuntime_HasSkippedSteps(
	t *testing.T,
) {
	tests := []struct {
		name string
		rt   runtime.ArrowRuntime
		want bool
	}{
		{name: "nothing ran"},
		{name: "a stop that skips them", rt: runtime.ArrowRuntime{Execution: &runtime.Execution{StepsSkipped: true}}, want: true},
		{name: "a stop that skipped them", rt: runtime.ArrowRuntime{LastReturn: &runtime.Return{StepsSkipped: true}}, want: true},
		{
			name: "a run after such a stop",
			rt: runtime.ArrowRuntime{
				Execution:  &runtime.Execution{},
				LastReturn: &runtime.Return{StepsSkipped: true},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.rt.HasSkippedSteps())
		})
	}
}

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
			rt := runtime.ArrowRuntime{PendingDepSync: tt.pending}

			assert.Equal(t, tt.want, rt.NeedsDependencies())
		})
	}
}

func TestArrowRuntime_PendingDeps(
	t *testing.T,
) {
	pending := runtime.DepSyncInfo{KeptDeps: []domain.Namespace{"github.com/u/java@v21"}}
	tests := []struct {
		name string
		rt   *runtime.ArrowRuntime
		want runtime.DepSyncInfo
	}{
		{name: "it never ran"},
		{name: "nothing changed", rt: &runtime.ArrowRuntime{}},
		{name: "something changed", rt: &runtime.ArrowRuntime{PendingDepSync: &pending}, want: pending},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.rt.PendingDeps())
		})
	}
}
