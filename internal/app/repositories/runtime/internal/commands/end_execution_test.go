package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/stop"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestEndExecution_EmitEvent_RecordsHowTheRunEnded(
	t *testing.T,
) {
	run := domainRuntime.Execution{
		ID:           "stop",
		Method:       domain.MethodStop,
		Steps:        []domainRuntime.StepProgress{},
		StepsSkipped: true,
		Variables:    map[string]string{"PORT": "7777"},
	}

	got := commands.EndExecution{
		Namespace:   testNs(),
		ExecutionID: "stop",
		Outcome:     domainRuntime.ExecutionOutcomeSuccess,
	}.EmitEvent(&domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateStopping, Execution: &run})

	assert.Equal(t, domainRuntime.ArrowRuntime{
		Ref:   testNs(),
		State: domain.ArrowStateReady,
		LastReturn: &domainRuntime.Return{
			ExecutionID:  "stop",
			Method:       domain.MethodStop,
			Outcome:      domainRuntime.ExecutionOutcomeSuccess,
			Steps:        []domainRuntime.StepProgress{},
			StepsSkipped: true,
			Variables:    map[string]string{"PORT": "7777"},
		},
	}, got)
}

func TestEndExecution_TheReturnRemembersItsJob(
	t *testing.T,
) {
	ax := buildAsynx(t)
	_, err := ax.Send(t.Context(), commands.BeginInstall{Namespace: testNs(), ExecutionID: "exec-1", JobID: "job-1", Holding: "/held"})
	require.NoError(t, err)

	_, err = ax.Send(t.Context(), commands.EndExecution{
		Namespace: testNs(), ExecutionID: "exec-1", Outcome: domainRuntime.ExecutionOutcomeSuccess,
	})
	require.NoError(t, err)

	got, err := ax.Get(t.Context(), testNs().String())
	require.NoError(t, err)
	assert.Equal(t, domainRuntime.ArrowRuntime{
		Ref:   testNs(),
		State: domain.ArrowStateReady,
		LastReturn: &domainRuntime.Return{
			ExecutionID: "exec-1", Method: domain.MethodInstall, Outcome: domainRuntime.ExecutionOutcomeSuccess,
			Steps: []domainRuntime.StepProgress{}, JobID: "job-1",
		},
	}, got)
}

func stoppingRow(
	from domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	return stop.Begin{Namespace: testNs(), ExecutionID: "stop"}.EmitEvent(&from)
}

func TestEndExecution_TheProgramGoesOn_IsRunningAgain(
	t *testing.T,
) {
	running := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	detached := busyRow(domain.ArrowStateDetached, "")
	left := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(4822), Group: 4821}}
	known := *running.Execution
	known.ProcessID, known.Group = left.ProcessID, left.Group
	tests := map[string]struct {
		row  domainRuntime.ArrowRuntime
		want *domainRuntime.Execution
	}{
		"its run goes on":     {running, &known},
		"nobody ran it since": {detached, &domainRuntime.Execution{ID: "stop", Method: domain.MethodExecute, IsOver: true, Family: domainRuntime.Family{ProcessID: left.ProcessID, Group: left.Group}}},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			row := stoppingRow(tc.row)

			got := commands.EndExecution{
				ExecutionID: "stop",
				Outcome:     domainRuntime.ExecutionOutcomeFailed,
				Left:        &left,
			}.EmitEvent(&row)

			assert.Equal(t, domain.ArrowStateRunning, got.State)
			assert.Equal(t, tc.want, got.Execution)
			assert.Equal(t, &left, got.Process)
			assert.Equal(t, row.SideRun, got.SideRun)
			assert.Equal(t, "stop", got.LastReturn.ExecutionID)
			assert.Equal(t, domain.MethodStop, got.LastReturn.Method)
			assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, got.LastReturn.Outcome)
		})
	}
}

func TestEndExecution_TheProgramGoesOn_KeepsItsInterface(
	t *testing.T,
) {
	running := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	running.Process.HasInterface = true
	row := stoppingRow(running)

	got := commands.EndExecution{ExecutionID: "stop", Left: &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(4821)}}}.EmitEvent(&row)

	assert.True(t, got.Process.HasInterface)
}
