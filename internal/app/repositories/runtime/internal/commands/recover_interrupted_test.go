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

func TestRecoverInterrupted_OnlyTheRunItRead(
	t *testing.T,
) {
	running := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	unnamed := busyRow(domain.ArrowStateInstalling, "")

	require.NoError(t, commands.RecoverInterrupted{ExecutionID: "main"}.Validate(&running))
	require.NoError(t, commands.RecoverInterrupted{}.Validate(&unnamed))
	require.ErrorIs(t, commands.RecoverInterrupted{ExecutionID: "earlier"}.Validate(&running), apperrors.ErrExecutionSuperseded)
	assert.ErrorIs(t, commands.RecoverInterrupted{ExecutionID: "earlier"}.Validate(&unnamed), apperrors.ErrExecutionSuperseded)
}

func TestRecoverInterrupted_WithARunBeside_ForgetsOnlyTheProcess(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)

	lost := commands.RecoverInterrupted{Namespace: testNs()}.EmitEvent(&row)

	assert.Nil(t, lost.Process)
	assert.Equal(t, row.SideRun, lost.SideRun)
}

func TestRecoverInterrupted_ADetachedNumberThatIsFree_IsReady(
	t *testing.T,
) {
	unidentified := &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 7}}}
	row := domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateDetached, Process: unidentified}
	cmd := commands.RecoverInterrupted{Namespace: testNs()}

	require.NoError(t, cmd.Validate(&row))
	assert.Equal(t, domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateReady}, cmd.EmitEvent(&row))

	row.Process = nil
	assert.ErrorIs(t, cmd.Validate(&row), asynxModels.ErrValidation)
}
