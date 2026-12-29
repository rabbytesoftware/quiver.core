package commands_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestAdvance_ChangesOnlyTheRunBeside(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	message := "exit status 2"
	cmd := runtimecmds.AdvanceSide{
		Namespace:   testNs(),
		ExecutionID: "side",
		ToStatus:    domainRuntime.StepStatusFailed,
		Error:       &message,
		Process:     started(91),
	}

	require.NoError(t, cmd.Validate(&row))
	got := cmd.EmitEvent(&row)

	run := *row.SideRun
	run.ProcessID, run.Group = program(91), 91
	run.Steps = []domainRuntime.StepProgress{{
		Step:   row.SideRun.Steps[0].Step,
		Status: domainRuntime.StepStatusFailed,
		Error:  &message,
	}}
	want := row
	want.SideRun = &run
	assert.Equal(t, want, got)
	assert.Equal(t, domainRuntime.StepStatusPending, row.SideRun.Steps[0].Status)
	assert.Equal(t, "runtime.side_advanced."+testNs().String(), cmd.EventName())
	assert.Equal(t, testNs().String(), cmd.AggregateID())
	assert.True(t, cmd.ShouldSnapshot())
}

func TestAdvance_NotItsRunOrStep_IsRefused(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)

	another := runtimecmds.AdvanceSide{ExecutionID: "main"}.Validate(&row)
	beyond := runtimecmds.AdvanceSide{ExecutionID: "side", StepIndex: 1}.Validate(&row)
	before := runtimecmds.AdvanceSide{ExecutionID: "side", StepIndex: -1}.Validate(&row)

	require.ErrorIs(t, another, apperrors.ErrExecutionSuperseded)
	require.ErrorIs(t, beyond, asynxModels.ErrValidation)
	require.ErrorIs(t, before, asynxModels.ErrValidation)
}
