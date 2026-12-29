package commands

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestTakenBack_RunsAgainWithTheProcessThatIsLeft(
	t *testing.T,
) {
	left := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 5, Birth: "1"}, Group: 4}}
	stopped := &domainRuntime.Execution{ID: "run", Method: "backup", Family: domainRuntime.Family{Group: 4}}
	tests := map[string]struct {
		stops *domainRuntime.Execution
		want  domainRuntime.Execution
	}{
		"its run is known": {stopped, domainRuntime.Execution{ID: "run", Method: "backup", Family: domainRuntime.Family{ProcessID: left.ProcessID, Group: 4}}},
		"nobody ran it":    {nil, domainRuntime.Execution{ID: "stop", Method: domain.MethodExecute, IsOver: true, Family: domainRuntime.Family{ProcessID: left.ProcessID, Group: 4}}},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			current := domainRuntime.ArrowRuntime{
				State:     domain.ArrowStateStopping,
				Execution: &domainRuntime.Execution{ID: "stop", Stops: tc.stops},
				Process:   &domainRuntime.Process{HasInterface: true},
			}

			got := takenBack(&current, left)

			assert.Equal(t, domain.ArrowStateRunning, got.State)
			assert.Equal(t, tc.want, *got.Execution)
			assert.Equal(t, left.ProcessID, got.Process.ProcessID)
			assert.True(t, got.Process.HasInterface)
		})
	}
}

func TestCarried_IsACopyOfWhateverIsThere(
	t *testing.T,
) {
	current := domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}

	got := carried(&current)
	got.State = domain.ArrowStateRunning

	assert.Equal(t, domain.ArrowStateReady, current.State)
	assert.Zero(t, carried(nil))
}

func TestDetached_KeepsTheNumberAndForgetsTheRun(
	t *testing.T,
) {
	process := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 7}}}
	side := &domainRuntime.Execution{ID: "side"}
	current := domainRuntime.ArrowRuntime{Ref: "a/b/c@v1", State: domain.ArrowStateStopping, Execution: &domainRuntime.Execution{ID: "stop"}, SideRun: side}

	got := detached(&current, process)

	assert.Equal(t, domainRuntime.ArrowRuntime{Ref: "a/b/c@v1", State: domain.ArrowStateDetached, Process: &process, SideRun: side}, got)
}
