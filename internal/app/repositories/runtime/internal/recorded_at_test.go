package runtimeinternal_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands/side"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestRecordedAt_IsWhenTheNumberWasSavedNotWhatCameLater(
	t *testing.T,
) {
	ax := newTestAsynxRuntime(t)
	row := withSide(savedWithoutABirth(domain.ArrowStateRunning, domain.MethodExecute, startedSteps()))
	saved, err := ax.SendWait(t.Context(), seededRow{row: row})
	require.NoError(t, err)
	_, err = ax.SendWait(t.Context(), side.End{Namespace: testNs(), ExecutionID: "side-1", Outcome: domainRuntime.ExecutionOutcomeCancelled})
	require.NoError(t, err)
	_, err = ax.SendWait(t.Context(), commands.RecordDetached{Namespace: testNs()})
	require.NoError(t, err)

	at, err := runtimeinternal.RecordedAt(t.Context(), ax, testNs(), arrowPID)
	require.NoError(t, err)
	assert.True(t, saved.OccurredAt.Equal(at))

	never, err := runtimeinternal.RecordedAt(t.Context(), ax, testNs(), stepPID)
	require.NoError(t, err)
	assert.True(t, never.IsZero())
}
