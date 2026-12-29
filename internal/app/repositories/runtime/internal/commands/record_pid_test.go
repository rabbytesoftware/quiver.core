package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestRecordPID_DuringAStop(
	t *testing.T,
) {
	saved := domainRuntime.Execution{ID: "run", PID: 7, StartedAt: "1/0"}
	testCases := []struct {
		name      string
		ofStopped bool
		want      domainRuntime.Execution
	}{
		{name: "of the run it stops", ofStopped: true, want: domainRuntime.Execution{ID: "run", PID: 42, StartedAt: "1/1"}},
		{name: "of a step of the stop", want: saved},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			run := saved
			current := &domainRuntime.ArrowRuntime{
				State:     domain.ArrowStateStopping,
				Execution: &domainRuntime.Execution{ID: "stop", Method: domain.MethodStop, Stopping: &run},
			}

			next := commands.RecordPID{ExecutionID: "stop", PID: 42, StartedAt: "1/1", OfStopped: tc.ofStopped}.EmitEvent(current)

			assert.Equal(t, 42, next.Execution.PID)
			assert.Equal(t, tc.want, *next.Execution.Stopping)
			assert.Equal(t, saved, run)
		})
	}
}
