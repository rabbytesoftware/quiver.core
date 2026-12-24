package router_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain/netbridge"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/router"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

const (
	tcp       = netbridge.ProtocolTCP
	opens9000 = "open 9000 tcp for 1h0m0s"
	opens9001 = "open 9001 tcp for 1h0m0s"
	closes    = "close 9000 tcp"
)

var errRefusal = errors.New("not today")

func TestRouter_Open_AsksTheNextOneAfterARefusal(
	t *testing.T,
) {
	first, second, third := &mocks.Router{}, &mocks.Router{}, &mocks.Router{}
	first.Refuse(errRefusal)
	r := router.New(found(first, second, third), time.Hour, newClock().now)

	require.NoError(t, r.Open(t.Context(), 9000, tcp))

	assert.Equal(t, []string{opens9000}, first.Asked())
	assert.Equal(t, []string{opens9000}, second.Asked())
	assert.Empty(t, third.Asked())
	assert.True(t, r.IsOpen(9000))
	assert.False(t, r.IsOpen(9001))
}

func TestRouter_Open_Refused(
	t *testing.T,
) {
	refusing := &mocks.Router{}
	refusing.Refuse(errRefusal)
	r := router.New(found(refusing), time.Hour, newClock().now)

	err := r.Open(t.Context(), 9000, tcp)

	require.ErrorIs(t, err, router.ErrRefused)
	require.ErrorIs(t, err, errRefusal)
	assert.False(t, r.IsOpen(9000))
}

func TestRouter_WhenAllKnownOnesRefuse_LooksAgainAndAsksOnceMore(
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

func TestRouter_Close_LooksAgainToo(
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

func TestRouter_LooksForARouterUntilThereIsOne(
	t *testing.T,
) {
	gateway := &mocks.Router{}
	r := router.New(inTurn(nil, []strategies.Strategy{gateway}), time.Hour, newClock().now)

	require.ErrorIs(t, r.Open(t.Context(), 9000, tcp), router.ErrRefused)
	require.NoError(t, r.Open(t.Context(), 9000, tcp))
	require.NoError(t, r.Open(t.Context(), 9001, tcp))

	assert.Equal(t, []string{opens9000, opens9001}, gateway.Asked())
}

func TestRouter_LooksAgainAfterASearchThatWasCutShort(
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

func TestRouter_TwoAtTheSameMoment_SearchOnce(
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

func TestRouter_ASearchIsNotWaitedForAfterACancel(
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

func TestRouter_NothingIsAskedForAContextThatIsOver(
	t *testing.T,
) {
	gateway := &mocks.Router{}
	r := router.New(found(gateway), time.Hour, newClock().now)
	over, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, r.Open(over, 9000, tcp), context.Canceled)
	require.ErrorIs(t, r.Close(over, 9000, tcp), context.Canceled)

	assert.Empty(t, gateway.Asked())
}

type interruptingGateway struct {
	mocks.Router
	interrupt context.CancelFunc
}

func (g *interruptingGateway) Forward(
	context.Context,
	int,
	netbridge.Protocol,
	time.Duration,
) (time.Duration, error) {
	g.interrupt()
	return 0, errRefusal
}

func TestRouter_InterruptedWhileAsking_DoesNotLookAgain(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	gateway := &interruptingGateway{interrupt: func() {}}
	searches := 0
	r := router.New(func(context.Context) []strategies.Strategy {
		searches++
		return []strategies.Strategy{gateway}
	}, time.Hour, newClock().now)
	require.ErrorIs(t, r.Open(ctx, 9000, tcp), errRefusal)
	gateway.interrupt = cancel

	require.ErrorIs(t, r.Open(ctx, 9000, tcp), context.Canceled)

	assert.Equal(t, 1, searches)
}

func TestRouter_Close_EveryOneHasToSayYes(
	t *testing.T,
) {
	first, second := &mocks.Router{}, &mocks.Router{}
	r := router.New(found(first, second), time.Hour, newClock().now)
	require.NoError(t, r.Open(t.Context(), 9000, tcp))
	first.Asked()
	second.Refuse(errRefusal)

	require.ErrorIs(t, r.Close(t.Context(), 9000, tcp), errRefusal)
	assert.False(t, r.IsOpen(9000), "it isn't told as open once it has to be closed")
	assert.True(t, r.MayBeOpen(9000))

	second.Refuse(nil)
	require.NoError(t, r.Close(t.Context(), 9000, tcp))
	assert.False(t, r.MayBeOpen(9000))
	assert.Equal(t, []string{closes, closes, closes}, first.Asked())
	assert.Equal(t, []string{closes, closes, closes}, second.Asked())
}
