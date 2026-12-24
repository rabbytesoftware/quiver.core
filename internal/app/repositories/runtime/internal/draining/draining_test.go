package draining_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/draining"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestWait_ReturnsOnceEveryOneShotDrainIsDone(
	t *testing.T,
) {
	drains := draining.New()
	first, ok := drains.Add(domain.MethodInstall)
	require.True(t, ok)
	second, ok := drains.Add(domain.MethodUpdate)
	require.True(t, ok)
	first()
	second()

	require.NoError(t, drains.Wait(context.Background()))
}

func TestWait_OneShotDrainStillRunning_ReturnsTheContextError(
	t *testing.T,
) {
	drains := draining.New()
	done, ok := drains.Add(domain.MethodInstall)
	require.True(t, ok)
	t.Cleanup(done)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.ErrorIs(t, drains.Wait(ctx), context.Canceled)
}

func TestWait_SupervisedDrainStillRunning_DoesNotWaitForIt(
	t *testing.T,
) {
	for _, method := range []string{domain.MethodExecute, "custom"} {
		t.Run(method, func(
			t *testing.T,
		) {
			drains := draining.New()
			done, ok := drains.Add(method)
			require.True(t, ok)
			t.Cleanup(done)

			require.NoError(t, drains.Wait(context.Background()))
		})
	}
}

func TestAdd_AfterWait_RefusesTheDrain(
	t *testing.T,
) {
	drains := draining.New()
	require.NoError(t, drains.Wait(context.Background()))

	done, ok := drains.Add(domain.MethodInstall)

	assert.False(t, ok)
	assert.Nil(t, done)
}

func TestAddAwaited_StillRunning_IsWaitedFor(
	t *testing.T,
) {
	drains := draining.New()
	done, ok := drains.AddAwaited()
	require.True(t, ok)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, drains.Wait(ctx), context.Canceled)
	done()
	require.NoError(t, drains.Wait(t.Context()))

	_, ok = drains.AddAwaited()
	assert.False(t, ok)
	_, ok = drains.Add(domain.MethodExecute)
	assert.False(t, ok)
}
