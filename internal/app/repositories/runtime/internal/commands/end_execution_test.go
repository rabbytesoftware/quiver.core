package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestEndExecution_EmitEvent_RecordsHowTheRunEnded(
	t *testing.T,
) {
	run := domainRuntime.Execution{
		ID:        "stop",
		Method:    domain.MethodStop,
		Steps:     []domainRuntime.StepProgress{},
		Variables: map[string]string{"PORT": "7777"},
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
			ExecutionID: "stop",
			Method:      domain.MethodStop,
			Outcome:     domainRuntime.ExecutionOutcomeSuccess,
			Steps:       []domainRuntime.StepProgress{},
			Variables:   map[string]string{"PORT": "7777"},
		},
	}, got)
}

func stoppingRow(
	from domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	return commands.BeginStop{Namespace: testNs(), ExecutionID: "stop"}.EmitEvent(&from)
}

func TestEndExecution_TheProgramGoesOn_IsRunningAgain(
	t *testing.T,
) {
	running := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	detached := busyRow(domain.ArrowStateDetached, "")
	left := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(4822), Group: 4821, First: program(4821)}}
	known := *running.Execution
	known.Family = left.Family
	tests := map[string]struct {
		row  domainRuntime.ArrowRuntime
		want *domainRuntime.Execution
	}{
		"its run goes on":     {running, &known},
		"nobody ran it since": {detached, &domainRuntime.Execution{ID: "stop", Method: domain.MethodExecute, IsOver: true, Family: left.Family}},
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

func TestEndExecution_TheStepOfTheProgramHasEnded_IsRunningWithoutOne(
	t *testing.T,
) {
	running := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	stopping := stoppingRow(running)
	row := commands.AdvanceStep{ExecutionID: "main", ToStatus: domainRuntime.StepStatusCompleted}.EmitEvent(&stopping)

	got := commands.EndExecution{ExecutionID: "stop", Left: heldProcess()}.EmitEvent(&row)

	assert.Equal(t, domain.ArrowStateRunning, got.State)
	assert.Equal(t, "main", got.Execution.ID)
	assert.Empty(t, got.Execution.Family)
	assert.Nil(t, got.Process)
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

func TestEndExecution_OfAStop_WithARunBeside_CarriesItAndForgetsTheProcess(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateStopping, domain.MethodStop)

	assertCarriesTheRunBeside(t, row, commands.EndExecution{Namespace: testNs(), ExecutionID: "main"}, nil)
}

func TestEndExecution_TheProgramsEndIsUnknown_ForgetsIt(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)

	ended := commands.EndExecution{ExecutionID: "main", Outcome: domainRuntime.ExecutionOutcomeUnknown}.EmitEvent(&row)

	assert.Nil(t, ended.Process)
	assert.Equal(t, row.SideRun, ended.SideRun)
	assert.Equal(t, domain.ArrowStateReady, ended.State)
	assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, ended.LastReturn.Outcome)
}

func TestEndExecution_NobodyKnowsWhoGoesOn_IsDetachedWithItsNumber(
	t *testing.T,
) {
	left := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 4822}}}
	row := stoppingRow(domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateDetached, Process: &left})

	got := commands.EndExecution{ExecutionID: "stop", Outcome: domainRuntime.ExecutionOutcomeFailed, Left: &left}.EmitEvent(&row)

	assert.Equal(t, domain.ArrowStateDetached, got.State)
	assert.Equal(t, &left, got.Process)
	assert.Nil(t, got.Execution)
	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, got.LastReturn.Outcome)
}
