package router_test

import (
	"context"
	"errors"
	"testing"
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

func searched(
	times *int,
	known ...strategies.Strategy,
) func(context.Context) []strategies.Strategy {
	return func(context.Context) []strategies.Strategy {
		*times++
		return known
	}
}

func TestRouter_Close_ThatIsRefused_SearchesOnceALease(
	t *testing.T,
) {
	at, gateway, searches := newClock(), &mocks.Router{}, 0
	gateway.Refuse(errRefusal)
	r := router.New(searched(&searches, gateway), time.Hour, at.now)
	first := r.Close(t.Context(), 9000, tcp)
	require.ErrorIs(t, first, errRefusal)
	require.NotErrorIs(t, first, router.ErrRefusedAgain)

	for range 3 {
		at.pass(15 * time.Minute)
		require.ErrorIs(t, r.Close(t.Context(), 9000, tcp), router.ErrRefusedAgain)
	}
	assert.Equal(t, 1, searches)

	at.pass(15 * time.Minute)
	require.NotErrorIs(t, r.Close(t.Context(), 9000, tcp), router.ErrRefusedAgain)
	assert.Equal(t, 2, searches)
	gateway.Refuse(nil)
	require.NoError(t, r.Close(t.Context(), 9000, tcp))
}

func TestRouter_Close_WithoutARouter_SearchesEveryTime(
	t *testing.T,
) {
	at, searches := newClock(), 0
	r := router.New(searched(&searches), time.Hour, at.now)

	require.NotErrorIs(t, r.Close(t.Context(), 9000, tcp), router.ErrRefusedAgain)
	require.ErrorIs(t, r.Close(t.Context(), 9000, tcp), router.ErrRefusedAgain)

	assert.Equal(t, 2, searches)
}
