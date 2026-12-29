package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestAdvanceStep_ItsProgramHasEnded_IsForgotten(
	t *testing.T,
) {
	fetch := []domainRuntime.StepProgress{{Step: domainStep.NewFetchStep("Get", "https://example.com/a", "a", "", "", true)}}
	tests := map[string]struct {
		steps  []domainRuntime.StepProgress
		status domainRuntime.StepStatus
		isGone bool
	}{
		"run step begins":    {shellSteps(), domainRuntime.StepStatusRunning, false},
		"run step is done":   {shellSteps(), domainRuntime.StepStatusCompleted, true},
		"run step failed":    {shellSteps(), domainRuntime.StepStatusFailed, true},
		"other step is done": {fetch, domainRuntime.StepStatusCompleted, false},
		"unknown step":       {[]domainRuntime.StepProgress{{}}, domainRuntime.StepStatusCompleted, false},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
			row.Execution.Steps = tc.steps

			got := commands.AdvanceStep{ExecutionID: "main", ToStatus: tc.status}.EmitEvent(&row)

			assert.Equal(t, tc.isGone, got.Process == nil)
			assert.Equal(t, !tc.isGone, got.Execution.IsIdentified())
			assert.Equal(t, program(4821), row.Execution.ProcessID)
		})
	}
}

func TestAdvanceStep_AStepOfTheStopEnds_KeepsTheProgramToStop(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	saves := domainStep.NewRunStep("Save", "save.sh", false, "", true)
	stopping := commands.BeginStop{ExecutionID: "stop", Steps: []domainStep.Step{saves}}.EmitEvent(&row)
	saving := commands.RecordPID{ExecutionID: "stop", Process: started(9)}.EmitEvent(&stopping)

	got := commands.AdvanceStep{ExecutionID: "stop", ToStatus: domainRuntime.StepStatusCompleted}.EmitEvent(&saving)

	assert.Equal(t, row.Process, got.Process)
	assert.Equal(t, row.Execution, got.Execution.Stops)
}

func TestAdvanceStep_AStepOfTheStopEndsWithoutAProgram_KeepsTheProgramToStop(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	saves := domainStep.NewRunStep("Save", "save.sh", false, "", false)
	stopping := commands.BeginStop{ExecutionID: "stop", Steps: []domainStep.Step{saves, saves}}.EmitEvent(&row)

	got := commands.AdvanceStep{ExecutionID: "stop", ToStatus: domainRuntime.StepStatusFailed}.EmitEvent(&stopping)

	assert.Equal(t, row.Process, got.Process)
	assert.Equal(t, domainRuntime.StepStatusFailed, got.Execution.Steps[0].Status)
	saving := commands.RecordPID{ExecutionID: "stop", Process: started(9)}.EmitEvent(&got)
	saved := commands.AdvanceStep{ExecutionID: "stop", StepIndex: 1, ToStatus: domainRuntime.StepStatusCompleted}.EmitEvent(&saving)
	assert.Equal(t, row.Process, saved.Process)
	assert.Empty(t, saved.Execution.Family)
}

func TestAdvanceStep_WithARunBeside_CarriesItAndTheProcess(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)

	assertCarriesTheRunBeside(t, row, commands.AdvanceStep{Namespace: testNs(), ExecutionID: "main"}, heldProcess())
}
