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

func TestRun_IsTheOneThatRunsOrTheOneItStops(
	t *testing.T,
) {
	run := &runtime.Execution{ID: "run"}
	stop := &runtime.Execution{ID: "stop", Stops: run}
	stopping := runtime.ArrowRuntime{Execution: stop}

	assert.Same(t, stop, stopping.Run("stop"))
	assert.Same(t, run, stopping.Run("run"))
	assert.Nil(t, stopping.Run("another"))
	assert.Nil(t, runtime.ArrowRuntime{Execution: run}.Run("another"))
	assert.Nil(t, runtime.ArrowRuntime{}.Run("run"))
}

func TestRuns_AreTheMainOneTheOneBesideAndTheOneBeingStopped(
	t *testing.T,
) {
	run, beside := runtime.Execution{ID: "run"}, runtime.Execution{ID: "beside"}
	stop := runtime.Execution{ID: "stop", Stops: &run}

	assert.Empty(t, runtime.ArrowRuntime{}.Runs())
	assert.Equal(t, []runtime.Execution{beside}, runtime.ArrowRuntime{SideRun: &beside}.Runs())
	assert.Equal(t, []runtime.Execution{stop, beside, run}, runtime.ArrowRuntime{Execution: &stop, SideRun: &beside}.Runs())
}

func TestPorts_AreThoseOfEveryRunOnce(
	t *testing.T,
) {
	run, beside := runtime.Execution{Ports: []string{"QUERY", "GAME"}}, runtime.Execution{Ports: []string{"BACKUP", "GAME"}}
	stop := runtime.Execution{Stops: &run}

	assert.Empty(t, runtime.ArrowRuntime{}.Ports())
	assert.Equal(t, []string{"BACKUP", "GAME", "QUERY"}, runtime.ArrowRuntime{Execution: &stop, SideRun: &beside}.Ports())
}
