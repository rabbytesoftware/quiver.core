package row_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/internal/row"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestTakenBack_RunsAgainWithTheProcessThatIsLeft(
	t *testing.T,
) {
	left := domainRuntime.Process{ProcessID: domainRuntime.ProcessID{PID: 5, Birth: "1"}, Family: domainRuntime.Family{Group: 4}}
	stopped := &domainRuntime.Execution{ID: "run", Method: "backup", Family: domainRuntime.Family{Group: 4}}
	tests := map[string]struct {
		stops *domainRuntime.Execution
		want  domainRuntime.Execution
	}{
		"its run is known": {stopped, domainRuntime.Execution{ID: "run", Method: "backup", ProcessID: left.ProcessID, Family: domainRuntime.Family{Group: 4}}},
		"nobody ran it":    {nil, domainRuntime.Execution{ID: "stop", Method: domain.MethodExecute, IsOver: true, ProcessID: left.ProcessID, Family: domainRuntime.Family{Group: 4}}},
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

			got := row.TakenBack(&current, left)

			assert.Equal(t, domain.ArrowStateRunning, got.State)
			assert.Equal(t, tc.want, *got.Execution)
			assert.Equal(t, left.ProcessID, got.Process.ProcessID)
			assert.True(t, got.Process.HasInterface)
		})
	}
}
