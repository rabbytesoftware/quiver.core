package shutdown_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
)

func TestGroup_StopEndsWhatRunsAndStartsNoOther(
	t *testing.T,
) {
	group := shutdown.NewGroup()
	ended := make(chan error, 2)
	run := func(ctx context.Context) {
		<-ctx.Done()
		ended <- ctx.Err()
	}
	require.True(t, group.Go(context.Background(), run))
	require.True(t, group.Go(context.Background(), run))

	err := group.Stop(context.Background())

	require.NoError(t, err)
	assert.Len(t, ended, 2)
	assert.False(t, group.Go(context.Background(), run))
}

type starter func(
	group shutdown.Group,
	ctx context.Context,
	run func(
		ctx context.Context,
	),
) bool

func saysByWhom(
	start starter,
) func(
	t *testing.T,
) {
	return func(
		t *testing.T,
	) {
		requireCauses(t, start)
	}
}

func requireCauses(
	t *testing.T,
	start starter,
) {
	t.Helper()
	group := shutdown.NewGroup()
	causes := make(chan error, 1)
	run := func(ctx context.Context) {
		<-ctx.Done()
		causes <- context.Cause(ctx)
	}
	ctx, cancel := context.WithCancel(t.Context())
	require.True(t, start(group, ctx, run))
	cancel()
	require.ErrorIs(t, <-causes, context.Canceled)
	require.True(t, start(group, t.Context(), run))
	ending, end := context.WithTimeout(t.Context(), time.Second)
	defer end()

	require.NoError(t, group.Stop(ending))

	require.ErrorIs(t, <-causes, shutdown.ErrEnding)
}

func TestGroup_WhatIsCancelledKnowsByWhom(
	t *testing.T,
) {
	starters := map[string]starter{
		"at once":             shutdown.Group.Go,
		"after half the time": shutdown.Group.Linger,
	}
	for name, start := range starters {
		t.Run(name, func(
			t *testing.T,
		) {
			synctest.Test(t, saysByWhom(start))
		})
	}
}

func TestGroup_WhatRunsEndsWithItsOwnContext(
	t *testing.T,
) {
	group := shutdown.NewGroup()
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error)
	require.True(t, group.Go(ctx, func(ctx context.Context) {
		<-ctx.Done()
		ended <- ctx.Err()
	}))

	cancel()

	require.ErrorIs(t, <-ended, context.Canceled)
	assert.NoError(t, group.Stop(context.Background()))
}

func TestGroup_StopLeavesWhatDoesNotEndWhenItsTimeIsUp(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		group := shutdown.NewGroup()
		deaf := make(chan struct{})
		require.True(t, group.Go(context.Background(), func(context.Context) { <-deaf }))
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		start := time.Now()

		err := group.Stop(ctx)

		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, time.Second, time.Since(start))
		close(deaf)
	})
}

func TestGroup_WaitStartsNoOtherAndLetsWhatRunsFinish(
	t *testing.T,
) {
	group := shutdown.NewGroup()
	finish := make(chan struct{})
	ended := make(chan error, 1)
	run := func(ctx context.Context) {
		<-finish
		ended <- ctx.Err()
	}
	require.True(t, group.Go(context.Background(), run))
	over, cancel := context.WithCancel(context.Background())
	cancel()

	require.ErrorIs(t, group.Wait(over), context.Canceled)
	assert.False(t, group.Go(context.Background(), run))
	close(finish)

	require.NoError(t, group.Wait(context.Background()))
	require.NoError(t, <-ended, "it was not interrupted")
	assert.NoError(t, group.Stop(context.Background()))
}

func TestGroup_ASecondStopFindsNothingLeft(
	t *testing.T,
) {
	group := shutdown.NewGroup()

	require.NoError(t, group.Stop(context.Background()))
	require.NoError(t, group.Stop(context.Background()))
}

func TestGroup_NothingIsLeftBehindWhenARunEnds(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		group := shutdown.NewGroup()
		ran := make(chan struct{})

		started := group.Go(context.Background(), func(context.Context) { close(ran) })
		<-ran

		assert.True(t, started)
	})
}

func TestLinger_StopLeavesItHalfOfTheTimeToEndByItself(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		group := shutdown.NewGroup()
		cancelled := make(chan time.Time, 1)
		require.True(t, group.Linger(t.Context(), func(
			ctx context.Context,
		) {
			<-ctx.Done()
			cancelled <- time.Now()
		}))
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		start := time.Now()

		require.NoError(t, group.Stop(ctx))

		assert.Equal(t, time.Second/2, (<-cancelled).Sub(start))
		assert.False(t, group.Linger(t.Context(), func(context.Context) {}))
	})
}

func TestLinger_StopHasAllTheTime_IsNotCancelled(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		group := shutdown.NewGroup()
		proceed, ended := make(chan struct{}), make(chan error, 1)
		require.True(t, group.Linger(t.Context(), func(
			ctx context.Context,
		) {
			<-proceed
			ended <- ctx.Err()
		}))
		stopped := make(chan error, 1)
		go func() { stopped <- group.Stop(context.Background()) }()
		synctest.Wait()

		close(proceed)

		require.NoError(t, <-stopped)
		assert.NoError(t, <-ended)
	})
}

func TestLinger_EndsWithItsOwnContext(
	t *testing.T,
) {
	group := shutdown.NewGroup()
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	require.True(t, group.Linger(ctx, func(
		ctx context.Context,
	) {
		<-ctx.Done()
		ended <- ctx.Err()
	}))

	cancel()

	require.ErrorIs(t, <-ended, context.Canceled)
	assert.NoError(t, group.Stop(t.Context()))
}

func TestLinger_WaitLeavesItAndAStopAfterItStillGivesItHalf(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		group := shutdown.NewGroup()
		ended := make(chan time.Duration, 1)
		began := time.Now()
		require.True(t, group.Linger(t.Context(), func(
			ctx context.Context,
		) {
			<-ctx.Done()
			ended <- time.Since(began)
		}))
		waiting, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		require.ErrorIs(t, group.Wait(waiting), context.DeadlineExceeded)
		stopping, end := context.WithTimeout(t.Context(), 10*time.Second)
		defer end()

		require.NoError(t, group.Stop(stopping))

		assert.Equal(t, 65*time.Second, <-ended)
	})
}
