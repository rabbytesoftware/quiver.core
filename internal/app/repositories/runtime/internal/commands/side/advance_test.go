package commands_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestAdvanceSideStep_ChangesOnlyTheRunBeside(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	message := "exit status 2"
	cmd := commands.AdvanceSideStep{
		Namespace:   testNs(),
		ExecutionID: "side",
		ToStatus:    domainRuntime.StepStatusFailed,
		Error:       &message,
		Output:      "disk is full\n",
		PID:         91,
		StartedAt:   opened,
	}

	require.NoError(t, cmd.Validate(&row))
	got := cmd.EmitEvent(&row)

	side := *row.SideRun
	side.PID = 91
	side.Steps = []domainRuntime.StepProgress{{
		Step:   row.SideRun.Steps[0].Step,
		Status: domainRuntime.StepStatusFailed,
		Error:  &message,
		Output: "disk is full\n",
	}}
	want := row
	want.SideRun = &side
	assert.Equal(t, want, got)
	assert.Equal(t, domainRuntime.StepStatusPending, row.SideRun.Steps[0].Status)
	assert.Equal(t, "runtime.side_advanced."+testNs().String(), cmd.EventName())
	assert.Equal(t, testNs().String(), cmd.AggregateID())
	assert.True(t, cmd.ShouldSnapshot())
}

func TestAdvanceSideStep_NotItsRunOrStep_IsRefused(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)

	another := commands.AdvanceSideStep{ExecutionID: "main"}.Validate(&row)
	beyond := commands.AdvanceSideStep{ExecutionID: "side", StepIndex: 1}.Validate(&row)
	before := commands.AdvanceSideStep{ExecutionID: "side", StepIndex: -1}.Validate(&row)

	require.ErrorIs(t, another, apperrors.ErrExecutionSuperseded)
	require.ErrorIs(t, beyond, asynxModels.ErrValidation)
	require.ErrorIs(t, before, asynxModels.ErrValidation)
}
