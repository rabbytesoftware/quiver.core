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

func TestEndSide_NothingBeside_IsRefused(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	row.SideRun = nil

	require.ErrorIs(t, commands.EndSide{ExecutionID: "side"}.Validate(&row), apperrors.ErrExecutionSuperseded)
	require.ErrorIs(t, commands.EndSide{ExecutionID: "side"}.Validate(nil), apperrors.ErrExecutionSuperseded)
}

func TestLifecycle_WithARunBeside_IsRefusedAsMethodRunning(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateReady, "")
	refused := map[string]asynxModels.Command[domainRuntime.ArrowRuntime]{
		"update":        commands.BeginUpdate{},
		"uninstall":     commands.BeginUninstall{},
		"custom method": commands.BeginExecution{Method: "backup"},
	}

	for name, cmd := range refused {
		t.Run(name, func(
			t *testing.T,
		) {
			err := cmd.Validate(&row)

			require.ErrorIs(t, err, asynxModels.ErrValidation)
			assert.True(t, isMethodRunning(err, "backup"))
		})
	}
	running := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	assert.NoError(t, commands.BeginStop{}.Validate(&running))
	assert.NoError(t, commands.BeginExecution{Method: domain.MethodExecute}.Validate(&row))
}

func isMethodRunning(
	err error,
	method string,
) bool {
	code, _, detail := apperrors.Describe(err)
	return code == "method_running" && detail["method"] == method
}
