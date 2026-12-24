package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestBeginStop_WithoutSteps_AsksWhateverRuns(
	t *testing.T,
) {
	quit := domainStep.NewSignalStep("Quit", domainStep.SignalKindGraceful, "", true)
	saves := domainStep.NewRunStep("Save", "save.sh", false, "", true)
	known := domainRuntime.ArrowRuntime{Process: &domainRuntime.Process{ProcessID: program(4821)}}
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

func TestBeginStop_StopsTheProgramThatIsRunningNow(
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
