package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestBeginStop_EmitEvent_Variables(
	t *testing.T,
) {
	running := map[string]string{"PORT": "7777"}
	resolved := map[string]string{"PORT": "7777", "WORKDIR": "/w"}
	tests := []struct {
		name  string
		given map[string]string
		want  map[string]string
	}{
		{name: "its own", given: resolved, want: resolved},
		{name: "none, so those of the run it stops", want: running},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ns := testNs()
			current := &domainRuntime.ArrowRuntime{
				Ref:       ns,
				State:     domain.ArrowStateRunning,
				Execution: &domainRuntime.Execution{ID: "run", PID: 7, Variables: running},
			}

			got := commands.BeginStop{Namespace: ns, ExecutionID: "stop", Variables: tt.given}.EmitEvent(current)

			want := domainRuntime.ArrowRuntime{
				Ref:   ns,
				State: domain.ArrowStateStopping,
				Execution: &domainRuntime.Execution{
					ID:        "stop",
					Method:    domain.MethodStop,
					Steps:     []domainRuntime.StepProgress{},
					Variables: tt.want,
					PID:       7,
				},
			}
			assert.Equal(t, want, got)
		})
	}
}

func TestBeginStop_KeepsWhatTheRunItStopsHolds(
	t *testing.T,
) {
	ax := buildAsynx(t)
	seedReadyRuntime(t, ax, testNs())
	_, err := ax.Send(t.Context(), commands.BeginExecution{
		Namespace: testNs(), ExecutionID: "run", Method: domain.MethodExecute,
		Ports: []string{"GAME_PORT"}, Service: true,
	})
	require.NoError(t, err)
	_, err = ax.Send(t.Context(), commands.RecordPID{Namespace: testNs(), ExecutionID: "run", PID: 42})
	require.NoError(t, err)

	_, err = ax.Send(t.Context(), commands.BeginStop{Namespace: testNs(), ExecutionID: "stop"})

	require.NoError(t, err)
	got, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, &domainRuntime.Execution{
		ID: "stop", Method: domain.MethodStop, Steps: []domainRuntime.StepProgress{}, PID: 42,
		Ports: []string{"GAME_PORT"}, Service: true,
	}, got.Execution)
}

func TestBeginStop_OfAProgramThatSurvivedCore(
	t *testing.T,
) {
	stop := commands.BeginStop{Namespace: testNs(), ExecutionID: "stop"}

	got := stop.EmitEvent(&domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateDetached})

	assert.Equal(t, domainRuntime.ArrowRuntime{
		Ref: testNs(), State: domain.ArrowStateStopping,
		Execution: &domainRuntime.Execution{ID: "stop", Method: domain.MethodStop, Steps: []domainRuntime.StepProgress{}},
	}, got)
}
