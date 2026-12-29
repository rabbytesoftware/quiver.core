package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestBegin_WithoutSteps_AsksWhateverRuns(
	t *testing.T,
) {
	quit := domainStep.NewSignalStep("Quit", domainStep.SignalKindGraceful, "", true)
	saves := domainStep.NewRunStep("Save", "save.sh", false, "", true)
	known := domainRuntime.ArrowRuntime{Process: &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(4821)}}}
	starting := domainRuntime.ArrowRuntime{Execution: &domainRuntime.Execution{ID: "main"}}
	tests := map[string]struct {
		row  domainRuntime.ArrowRuntime
		cmd  commands.BeginStop
		want []domainRuntime.StepProgress
	}{
		"a known process":            {known, commands.BeginStop{}, []domainRuntime.StepProgress{{Step: quit, Status: domainRuntime.StepStatusPending}}},
		"a run that is only started": {starting, commands.BeginStop{}, []domainRuntime.StepProgress{{Step: quit, Status: domainRuntime.StepStatusPending}}},
		"steps of its own": {known, commands.BeginStop{Steps: []domainStep.Step{saves}}, []domainRuntime.StepProgress{
			{Step: saves, Status: domainRuntime.StepStatusPending},
		}},
		"nothing runs": {domainRuntime.ArrowRuntime{}, commands.BeginStop{}, []domainRuntime.StepProgress{}},
	}
	for name, tt := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tt.want, tt.cmd.EmitEvent(&tt.row).Execution.Steps)
		})
	}
}

func TestBegin_StopsTheProgramThatIsRunningNow(
	t *testing.T,
) {
	running := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	betweenPrograms := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	betweenPrograms.Process = nil

	got := commands.BeginStop{ExecutionID: "stop"}.EmitEvent(&running)
	assert.Equal(t, program(4821), got.Execution.ProcessID)
	assert.Equal(t, running.Execution, got.Execution.Stops)
	assert.Equal(t, running.Process, got.Process)

	assert.False(t, commands.BeginStop{}.EmitEvent(&betweenPrograms).Execution.IsIdentified())
	assert.False(t, commands.BeginStop{}.EmitEvent(nil).Execution.IsIdentified())
}

func TestBegin_KeepsWhatTheRunItStopsHolds(
	t *testing.T,
) {
	ready := domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateReady}
	begun := commands.BeginExecution{
		Namespace: testNs(), ExecutionID: "run", Method: domain.MethodExecute, WorkDir: "/work",
	}.EmitEvent(&ready)
	running := commands.RecordPID{Namespace: testNs(), ExecutionID: "run", Process: started(42)}.EmitEvent(&begun)

	got := commands.BeginStop{Namespace: testNs(), ExecutionID: "stop"}.EmitEvent(&running)

	assert.Equal(t, "run", got.Execution.Stops.ID)
	assert.Equal(t, "/work", got.Execution.Stops.WorkDir)
}

func TestBegin_OfAProgramThatSurvivedCore(
	t *testing.T,
) {
	got := commands.BeginStop{Namespace: testNs(), ExecutionID: "stop"}.EmitEvent(&domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateDetached})

	assert.Equal(t, domainRuntime.ArrowRuntime{
		Ref: testNs(), State: domain.ArrowStateStopping,
		Execution: &domainRuntime.Execution{ID: "stop", Method: domain.MethodStop, Steps: []domainRuntime.StepProgress{}},
	}, got)
}

func TestBegin_WithARunBeside_IsAllowedAndCarriesIt(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)

	got := commands.BeginStop{Namespace: testNs()}.EmitEvent(&row)

	assert.NoError(t, commands.BeginStop{}.Validate(&row))
	assert.Equal(t, row.SideRun, got.SideRun)
	assert.Equal(t, row.LastSideReturn, got.LastSideReturn)
	assert.Equal(t, row.Process, got.Process)
	assert.Equal(t, testNs(), got.Ref)
}
