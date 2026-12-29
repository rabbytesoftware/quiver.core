package commands_test

import (
	"testing"

	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const openedRow = domain.Namespace("github.com/user/editor@stable")

func openedByHand() *domainRuntime.ArrowRuntime {
	resting := &domainRuntime.ArrowRuntime{
		Ref:        openedRow,
		State:      domain.ArrowStateReady,
		LastReturn: &domainRuntime.Return{Method: domain.MethodInstall, Outcome: domainRuntime.ExecutionOutcomeSuccess},
	}
	opened := commands.BeginExecution{
		Namespace: openedRow,
		Method:    domain.MethodExecute,
		PID:       7,
		StartedAt: "then",
	}.EmitEvent(resting)
	return &opened
}

func TestOpenedByHand_BlocksNothing(
	t *testing.T,
) {
	opened := openedByHand()
	require.True(t, opened.Execution.WasOpenedByHand())
	testCases := []struct {
		name    string
		command asynxModels.Command[domainRuntime.ArrowRuntime]
		want    domain.ArrowState
	}{
		{name: "an update", command: commands.BeginUpdate{Namespace: openedRow}, want: domain.ArrowStateUpdating},
		{name: "an uninstall", command: commands.BeginUninstall{Namespace: openedRow}, want: domain.ArrowStateUninstalling},
		{name: "changed dependencies", command: commands.MarkOutdated{Namespace: openedRow}, want: domain.ArrowStateOutdated},
		{name: "a method", command: commands.BeginExecution{Namespace: openedRow, Method: "backup"}, want: domain.ArrowStateRunning},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, tc.command.Validate(opened))

			next := tc.command.EmitEvent(opened)

			assert.Equal(t, tc.want, next.State)
			assert.Equal(t, opened.LastReturn, next.LastReturn)
			assert.False(t, next.Execution.WasOpenedByHand())
		})
	}
}

func TestOpenedByHand_IsNotOpenedAgain(
	t *testing.T,
) {
	again := commands.BeginExecution{Namespace: openedRow, Method: domain.MethodExecute}

	assert.ErrorIs(t, again.Validate(openedByHand()), asynxModels.ErrValidation)
}
