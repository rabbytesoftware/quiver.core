package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/stop"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestRecordPID_WhileRunning_RemembersTheProcess(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)

	got := commands.RecordPID{ExecutionID: "main", Process: started(77)}.EmitEvent(&row)

	assert.Equal(t, new(started(77)), got.Process)
	assert.Equal(t, program(77), got.Execution.ProcessID)
	assert.Equal(t, 77, got.Execution.Group)
	assert.Equal(t, program(4821), row.Execution.ProcessID)
}

func TestRecordPID_StartedWhileItIsStopped_IsTheOneToStop(
	t *testing.T,
) {
	window := domainStep.NewRunStep("Show", "show", false, "", true).WithUI(domainStep.UIOptions{})
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	row.Execution.Steps = []domainRuntime.StepProgress{{Step: window}}
	row.Execution.ProcessID = domainRuntime.ProcessID{}
	row.Process = nil
	stopping := stop.Begin{Namespace: testNs(), ExecutionID: "stop"}.EmitEvent(&row)
	cmd := commands.RecordPID{Namespace: testNs(), ExecutionID: "main", Process: started(77)}

	require.NoError(t, cmd.Validate(&stopping))
	got := cmd.EmitEvent(&stopping)

	assert.Equal(t, &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(77), Group: 77}, HasInterface: true}, got.Process)
	assert.Equal(t, program(77), got.Execution.Stops.ProcessID)
	assert.Equal(t, "stop", got.Execution.ID)
	assert.False(t, stopping.Execution.Stops.IsIdentified())
}

func TestRecordPID_AnotherOneCarriesTheProgramOn_KeepsItsGroupAndInterface(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	after := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(78), Group: 77}, HasInterface: true}

	got := commands.RecordPID{ExecutionID: "main", Process: after}.EmitEvent(&row)

	assert.Equal(t, &after, got.Process)
	assert.Equal(t, 77, got.Execution.Group)
}

func TestRecordPID_OfAStop_WithARunBeside_CarriesItAndTheProcess(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateStopping, domain.MethodStop)

	assertCarriesTheRunBeside(t, row, commands.RecordPID{Namespace: testNs(), ExecutionID: "main", Process: started(9)}, heldProcess())
}
