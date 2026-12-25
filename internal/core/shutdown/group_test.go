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
