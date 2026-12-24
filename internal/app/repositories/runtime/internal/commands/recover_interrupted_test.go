package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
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
