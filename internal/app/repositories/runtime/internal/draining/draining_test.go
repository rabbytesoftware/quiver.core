package draining_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/draining"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestWait_ReturnsOnceEveryOneShotDrainIsDone(t *testing.T) {
	var drains draining.Draining
	first, ok := drains.Add(domain.MethodInstall)
	require.True(t, ok)
	second, ok := drains.Add(domain.MethodUpdate)
	require.True(t, ok)
	first()
	second()

	require.NoError(t, drains.Wait(context.Background()))
}

func TestWait_OneShotDrainStillRunning_ReturnsTheContextError(t *testing.T) {
	var drains draining.Draining
	done, ok := drains.Add(domain.MethodInstall)
	require.True(t, ok)
	t.Cleanup(done)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.ErrorIs(t, drains.Wait(ctx), context.Canceled)
}

func TestWait_SupervisedDrainStillRunning_DoesNotWaitForIt(t *testing.T) {
	for _, method := range []string{domain.MethodExecute, "custom"} {
		t.Run(method, func(t *testing.T) {
			var drains draining.Draining
			done, ok := drains.Add(method)
			require.True(t, ok)
			t.Cleanup(done)

			require.NoError(t, drains.Wait(context.Background()))
		})
	}
}

func TestAdd_AfterWait_RefusesTheDrain(t *testing.T) {
	var drains draining.Draining
	require.NoError(t, drains.Wait(context.Background()))

	done, ok := drains.Add(domain.MethodInstall)

	assert.False(t, ok)
	assert.Nil(t, done)
}
