package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func running() domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{
		Ref:        testNs(),
		State:      domain.ArrowStateRunning,
		Execution:  &domainRuntime.Execution{ID: "own", Method: domain.MethodExecute, PID: 7, StartedAt: "1/0"},
		LastReturn: &domainRuntime.Return{ExecutionID: "earlier"},
	}
}

func beside() commands.BeginBeside {
	return commands.BeginBeside{
		Namespace:   testNs(),
		ExecutionID: "beside",
		Method:      "reload",
		AvailableIn: []domain.ArrowState{domain.ArrowStateRunning},
		Steps:       []domainStep.Step{domainStep.NewRunStep("s", "echo hi", false, "", true)},
	}
}

func TestBeginBeside_Validate(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		change func(row *domainRuntime.ArrowRuntime, cmd *commands.BeginBeside)
		isOK   bool
	}{
		{name: "beside a running arrow", change: func(*domainRuntime.ArrowRuntime, *commands.BeginBeside) {}, isOK: true},
		{name: "another state", change: func(row *domainRuntime.ArrowRuntime, _ *commands.BeginBeside) { row.State = domain.ArrowStateStopping }},
		{name: "no run", change: func(row *domainRuntime.ArrowRuntime, _ *commands.BeginBeside) { row.Execution = nil }},
		{name: "a run of an older version", change: func(row *domainRuntime.ArrowRuntime, _ *commands.BeginBeside) { row.Execution.ID = "" }},
		{name: "a second one", change: func(row *domainRuntime.ArrowRuntime, _ *commands.BeginBeside) {
			row.Execution.Beside = &domainRuntime.Execution{ID: "first"}
		}},
		{name: "the method the arrow runs", change: func(_ *domainRuntime.ArrowRuntime, cmd *commands.BeginBeside) { cmd.Method = domain.MethodExecute }},
		{name: "a method for a ready arrow", change: func(_ *domainRuntime.ArrowRuntime, cmd *commands.BeginBeside) {
			cmd.AvailableIn = []domain.ArrowState{domain.ArrowStateReady}
		}},
		{name: "a step with an interface", change: func(_ *domainRuntime.ArrowRuntime, cmd *commands.BeginBeside) {
			cmd.Steps = []domainStep.Step{domainStep.RunStep{}.WithUI(domainStep.UIOptions{Static: "."})}
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			row, cmd := running(), beside()
			tc.change(&row, &cmd)

			err := cmd.Validate(&row)

			assert.Equal(t, tc.isOK, err == nil)
			assert.Equal(t, !tc.isOK, isValidationErr(err))
		})
	}
	assert.True(t, isValidationErr(beside().Validate(nil)))
}

func TestBeside_ItsProgressAndItsEnd_LeaveTheArrowsOwnRunAlone(
	t *testing.T,
) {
	row := running()
	row.Execution.Variables = map[string]string{"GAME_PORT": "25565"}
	begin := beside()
	begin.Variables = map[string]string{"GAME_PORT": "1", "QUERY_PORT": "27015"}

	begun := begin.EmitEvent(&row)
	assert.Nil(t, row.Execution.Beside)
	assert.Len(t, row.Execution.Variables, 1)
	own := *row.Execution
	own.Variables = map[string]string{"GAME_PORT": "25565", "QUERY_PORT": "27015"}
	advance := commands.AdvanceStep{ExecutionID: "beside", ToStatus: domainRuntime.StepStatusCompleted}
	require.NoError(t, advance.Validate(&begun))
	advanced := advance.EmitEvent(&begun)
	pid := commands.RecordPID{ExecutionID: "beside", PID: 42, StartedAt: "1/1"}
	require.NoError(t, pid.Validate(&advanced))
	recorded := pid.EmitEvent(&advanced)

	assert.Equal(t, domainRuntime.StepStatusPending, begun.Execution.Beside.Steps[0].Status)
	assert.Equal(t, domainRuntime.StepStatusCompleted, recorded.Execution.Beside.Steps[0].Status)
	assert.Equal(t, 42, recorded.Execution.Beside.PID)
	assert.Equal(t, 7, recorded.Execution.PID)

	end := commands.EndExecution{Namespace: testNs(), ExecutionID: "beside", Outcome: domainRuntime.ExecutionOutcomeFailed}
	require.NoError(t, end.Validate(&recorded))
	ended := end.EmitEvent(&recorded)
	assert.Equal(t, domain.ArrowStateRunning, ended.State)
	assert.Equal(t, own, *ended.Execution)
	assert.Equal(t, "reload", ended.LastReturn.Method)
	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, ended.LastReturn.Outcome)
	assert.ErrorIs(t, end.Validate(&ended), apperrors.ErrExecutionSuperseded)
}

func TestBeside_AFailedStop_GivesTheRunBackWithoutIt(
	t *testing.T,
) {
	row := running()
	begun := beside().EmitEvent(&row)
	stopping := commands.BeginStop{Namespace: testNs(), ExecutionID: "stop"}.EmitEvent(&begun)

	back := commands.EndExecution{Namespace: testNs(), ExecutionID: "stop", StillRuns: true}.EmitEvent(&stopping)

	assert.Equal(t, 7, back.Execution.PID)
	assert.Nil(t, back.Execution.Beside)
}
