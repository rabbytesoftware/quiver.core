package router_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/router"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

func TestFinder_WhenAllKnownOnesRefuse_LooksAgainAndAsksOnceMore(
	t *testing.T,
) {
	old, replaced := &mocks.Router{}, &mocks.Router{}
	r := router.New(inTurn([]strategies.Strategy{old}, []strategies.Strategy{replaced}), time.Hour, newClock().now)
	require.NoError(t, r.Open(t.Context(), 9000, tcp))
	old.Refuse(errRefusal)
	old.Asked()

	require.NoError(t, r.Open(t.Context(), 9001, tcp))
	require.NoError(t, r.Close(t.Context(), 9001, tcp))

	assert.Equal(t, []string{opens9001}, old.Asked())
	assert.Equal(t, []string{opens9001, "close 9001 tcp"}, replaced.Asked())
}

func TestFinder_Close_LooksAgainToo(
	t *testing.T,
) {
	old, replaced := &mocks.Router{}, &mocks.Router{}
	r := router.New(inTurn([]strategies.Strategy{old}, []strategies.Strategy{replaced}), time.Hour, newClock().now)
	require.NoError(t, r.Open(t.Context(), 9000, tcp))
	old.Refuse(errRefusal)

	require.NoError(t, r.Close(t.Context(), 9000, tcp))

	assert.Equal(t, []string{closes}, replaced.Asked())
	assert.False(t, r.MayBeOpen(9000))
}

func TestFinder_LooksForARouterUntilThereIsOne(
	t *testing.T,
) {
	gateway := &mocks.Router{}
	r := router.New(inTurn(nil, []strategies.Strategy{gateway}), time.Hour, newClock().now)

	require.ErrorIs(t, r.Open(t.Context(), 9000, tcp), router.ErrRefused)
	require.NoError(t, r.Open(t.Context(), 9000, tcp))
	require.NoError(t, r.Open(t.Context(), 9001, tcp))

	assert.Equal(t, []string{opens9000, opens9001}, gateway.Asked())
}

func TestFinder_LooksAgainAfterASearchThatWasCutShort(
	t *testing.T,
) {
	partly, wholly := &mocks.Router{}, &mocks.Router{}
	partly.Refuse(errRefusal)
	ctx, cancel := context.WithCancel(t.Context())
	next := inTurn([]strategies.Strategy{partly}, []strategies.Strategy{wholly})
	r := router.New(func(ctx context.Context) []strategies.Strategy {
		cancel()
		return next(ctx)
	}, time.Hour, newClock().now)

	require.Error(t, r.Open(ctx, 9000, tcp))
	require.NoError(t, r.Open(t.Context(), 9001, tcp))

	assert.Equal(t, []string{opens9000}, partly.Asked())
	assert.Equal(t, []string{opens9001}, wholly.Asked())
}

func TestFinder_TwoAtTheSameMoment_SearchOnce(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		gateway := &mocks.Router{}
		searches, answered := 0, make(chan struct{})
		r := router.New(func(context.Context) []strategies.Strategy {
			searches++
			<-answered
			return []strategies.Strategy{gateway}
		}, time.Hour, newClock().now)
		opened := make(chan error, 2)
		go func() { opened <- r.Open(t.Context(), 9000, tcp) }()
		go func() { opened <- r.Open(t.Context(), 9001, tcp) }()
		synctest.Wait()

		close(answered)

		require.NoError(t, errors.Join(<-opened, <-opened))
		assert.Equal(t, 1, searches)
		assert.ElementsMatch(t, []string{opens9000, opens9001}, gateway.Asked())
	})
}

func TestFinder_ASearchIsNotWaitedForAfterACancel(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		answered := make(chan struct{})
		r := router.New(func(context.Context) []strategies.Strategy {
			<-answered
			return nil
		}, time.Hour, newClock().now)
		first, second := make(chan error, 1), make(chan error, 1)
		go func() { first <- r.Open(t.Context(), 9000, tcp) }()
		synctest.Wait()
		waiting, giveUp := context.WithCancel(t.Context())
		go func() { second <- r.Open(waiting, 9001, tcp) }()
		synctest.Wait()

		giveUp()

		require.ErrorIs(t, <-second, router.ErrRefused)
		close(answered)
		require.ErrorIs(t, <-first, router.ErrRefused)
	})
}
