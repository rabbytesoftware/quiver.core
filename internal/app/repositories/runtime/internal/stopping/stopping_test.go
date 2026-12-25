package stopping_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/stopping"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const database = domain.Namespace("github.com/acme/database@v2")

func reading(
	state *atomic.Value,
) stopping.StateFn {
	return func(context.Context, domain.Namespace) (domain.ArrowState, error) {
		return state.Load().(domain.ArrowState), nil
	}
}

func awaited(
	ctx context.Context,
	s stopping.Stopping,
) <-chan error {
	over := make(chan error, 1)
	go func() { over <- s.Await(ctx, database) }()
	synctest.Wait()
	return over
}

func TestAwait_EndsWhenTheStateIsLeft(
	t *testing.T,
) {
	for _, after := range []domain.ArrowState{domain.ArrowStateReady, domain.ArrowStateAbsent, domain.ArrowStateRunning} {
		t.Run(string(after), func(t *testing.T) {
			synctest.Test(t, endsWhenItIs(after))
		})
	}
}

func endsWhenItIs(
	after domain.ArrowState,
) func(t *testing.T) {
	return func(t *testing.T) {
		var state atomic.Value
		state.Store(domain.ArrowStateStopping)
		s := stopping.New(reading(&state))
		first, second := awaited(t.Context(), s), awaited(t.Context(), s)

		state.Store(domain.ArrowStateDraining)
		s.Changed(database)
		synctest.Wait()
		assert.Empty(t, first)
		assert.Empty(t, second)

		state.Store(after)
		s.Changed("github.com/acme/other@v1")
		s.Changed(database)
		s.Changed(database)

		require.NoError(t, <-first)
		require.NoError(t, <-second)
		assert.Zero(t, stopping.Waiting(s))
	}
}

func TestAwait_NothingToWaitFor(
	t *testing.T,
) {
	for _, now := range []domain.ArrowState{domain.ArrowStateAbsent, domain.ArrowStateReady, domain.ArrowStateRunning, domain.ArrowStateDetached} {
		t.Run(string(now), func(t *testing.T) {
			var state atomic.Value
			state.Store(now)

			require.NoError(t, stopping.New(reading(&state)).Await(t.Context(), database))
		})
	}
}

func TestAwaitUninstall_EndsWhenTheUninstallDoes(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		var state atomic.Value
		state.Store(domain.ArrowStateUninstalling)
		s := stopping.New(reading(&state))
		over := make(chan error, 1)
		go func() { over <- s.AwaitUninstall(t.Context(), database) }()
		synctest.Wait()
		assert.Empty(t, over)

		state.Store(domain.ArrowStateAbsent)
		s.Changed(database)

		require.NoError(t, <-over)
		assert.Zero(t, stopping.Waiting(s))
	})
}

func TestAwaitUninstall_LeavesAStopAlone(
	t *testing.T,
) {
	var state atomic.Value
	state.Store(domain.ArrowStateStopping)

	require.NoError(t, stopping.New(reading(&state)).AwaitUninstall(t.Context(), database))
}

func TestAwait_GivesUpWithItsCaller(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		var state atomic.Value
		state.Store(domain.ArrowStateStopping)
		s := stopping.New(reading(&state))
		ctx, giveUp := context.WithCancel(t.Context())
		over := awaited(ctx, s)

		giveUp()

		require.ErrorIs(t, <-over, context.Canceled)
		assert.Zero(t, stopping.Waiting(s))
	})
}

func TestAwait_AStateThatCannotBeRead(
	t *testing.T,
) {
	unreadable := errors.New("disk gone")
	s := stopping.New(func(context.Context, domain.Namespace) (domain.ArrowState, error) { return "", unreadable })

	require.ErrorIs(t, s.Await(t.Context(), database), unreadable)
	require.ErrorIs(t, s.AwaitUninstall(t.Context(), database), unreadable)
}
