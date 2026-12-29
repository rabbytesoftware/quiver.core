package models

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestExecution_AwaitProgram_IsTheOneOfTheStepThatRuns(
	t *testing.T,
) {
	exec := NewExecution()
	first := Event{Kind: EventKindPID, PID: 1, StartedAt: "1/1"}
	second := Event{Kind: EventKindPID, PID: 2, StartedAt: "1/2"}

	exec.Emit(first)
	got, isRunning, err := exec.AwaitProgram(t.Context())
	require.NoError(t, err)
	assert.True(t, isRunning)
	assert.Equal(t, first, got)

	exec.Emit(Event{Kind: EventKindStepCompleted})
	exec.Emit(second)
	got, isRunning, err = exec.AwaitProgram(t.Context())
	require.NoError(t, err)
	assert.True(t, isRunning)
	assert.Equal(t, second, got)
}

func TestExecution_AwaitProgram_TheRunEndsWithoutOne(
	t *testing.T,
) {
	exec := NewExecution()
	exec.Emit(Event{Kind: EventKindPID, PID: 1})
	exec.Emit(Event{Kind: EventKindStepFailed})
	exec.Finish(domainRuntime.ExecutionOutcomeFailed)

	_, isRunning, err := exec.AwaitProgram(t.Context())

	require.NoError(t, err)
	assert.False(t, isRunning)
}

func TestExecution_AwaitProgram_EndsWithItsContext(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, isRunning, err := NewExecution().AwaitProgram(ctx)

	require.ErrorIs(t, err, context.Canceled)
	assert.False(t, isRunning)
}

func TestExecution_AProgramIsKnownEvenWhenNobodyReadsTheEvents(
	t *testing.T,
) {
	exec := NewExecution()
	for range 2 * cap(exec.events) {
		exec.Emit(Event{Kind: EventKindStepStarted})
	}
	exec.Emit(Event{Kind: EventKindPID, PID: 1})

	got, _, err := exec.AwaitProgram(t.Context())

	require.NoError(t, err)
	assert.Equal(t, 1, got.PID)
}

func TestExecution_Halt(
	t *testing.T,
) {
	exec := NewExecution()
	assert.False(t, exec.IsHalted())

	exec.Halt()

	assert.True(t, exec.IsHalted())
}
