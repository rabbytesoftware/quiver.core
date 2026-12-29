package commands_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestEnd_ArrowHadStopped_RecordsHowItEnded(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateReady, "")
	cmd := runtimecmds.EndSide{Namespace: testNs(), ExecutionID: "side", Outcome: domainRuntime.ExecutionOutcomeCancelled}

	require.NoError(t, cmd.Validate(&row))
	got := cmd.EmitEvent(&row)

	want := row
	want.SideRun = nil
	want.LastSideReturn = &domainRuntime.Return{
		ExecutionID: "side",
		Method:      "backup",
		Outcome:     domainRuntime.ExecutionOutcomeCancelled,
		Steps:       shellSteps(),
	}
	assert.Equal(t, want, got)
	assert.Equal(t, "runtime.side_ended."+testNs().String(), cmd.EventName())
	assert.Equal(t, testNs().String(), cmd.AggregateID())
	assert.True(t, cmd.ShouldSnapshot())
}

func TestEndSide_NothingBeside_IsRefused(
	t *testing.T,
) {
	row := busyRow(domain.ArrowStateRunning, domain.MethodExecute)
	row.SideRun = nil

	require.ErrorIs(t, runtimecmds.EndSide{ExecutionID: "side"}.Validate(&row), apperrors.ErrExecutionSuperseded)
	require.ErrorIs(t, runtimecmds.EndSide{ExecutionID: "side"}.Validate(nil), apperrors.ErrExecutionSuperseded)
}
