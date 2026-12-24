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

var errRefusal = errors.New("not today")

type clock struct {
	at time.Time
}

func (c *clock) now() time.Time {
	return c.at
}

func newClock() *clock {
	return &clock{at: time.Date(2026, time.December, 23, 12, 0, 0, 0, time.UTC)}
}

func found(
	known ...strategies.Strategy,
) func(context.Context) []strategies.Strategy {
	return func(context.Context) []strategies.Strategy { return known }
}

func TestRouter_Open_AsksTheNextOneAfterARefusal(
	t *testing.T,
) {
	first, second, third := &mocks.Router{}, &mocks.Router{}, &mocks.Router{}
	first.Refuse(errRefusal)
	r := router.New(found(first, second, third), time.Hour, newClock().now)

	require.NoError(t, r.Open(context.Background(), 9000, netbridge.ProtocolTCP))

	assert.Equal(t, []string{"open 9000 tcp for 1h0m0s"}, first.Asked())
	assert.Equal(t, []string{"open 9000 tcp for 1h0m0s"}, second.Asked())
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

	err := r.Open(context.Background(), 9000, netbridge.ProtocolTCP)

	require.ErrorIs(t, err, router.ErrRefused)
	require.ErrorIs(t, err, errRefusal)
	assert.False(t, r.IsOpen(9000))
}

func TestRouter_IsOpen_UntilTheLeaseRunsOut(
	t *testing.T,
) {
	at := newClock()
	gateway := &mocks.Router{}
	r := router.New(found(gateway), time.Hour, at.now)
	require.NoError(t, r.Open(context.Background(), 9000, netbridge.ProtocolTCP))
	gateway.Refuse(errRefusal)

	at.at = at.at.Add(30 * time.Minute)
	require.Error(t, r.Open(context.Background(), 9000, netbridge.ProtocolTCP))
	assert.True(t, r.IsOpen(9000), "the first lease still has half an hour")

	at.at = at.at.Add(30 * time.Minute)
	assert.False(t, r.IsOpen(9000))

	gateway.Refuse(nil)
	require.NoError(t, r.Open(context.Background(), 9000, netbridge.ProtocolTCP))
	assert.True(t, r.IsOpen(9000))
}

func TestRouter_Close_AsksAllOfThem(
	t *testing.T,
) {
	first, second := &mocks.Router{}, &mocks.Router{}
	r := router.New(found(first, second), time.Hour, newClock().now)
	require.NoError(t, r.Open(context.Background(), 9000, netbridge.ProtocolUDP))
	first.Asked()
	second.Refuse(errRefusal)

	require.NoError(t, r.Close(context.Background(), 9000, netbridge.ProtocolUDP))

	assert.Equal(t, []string{"close 9000 udp"}, first.Asked())
	assert.Equal(t, []string{"close 9000 udp"}, second.Asked())
	assert.False(t, r.IsOpen(9000))
}

func TestRouter_Close_Refused(
	t *testing.T,
) {
	gateway := &mocks.Router{}
	r := router.New(found(gateway), time.Hour, newClock().now)
	require.NoError(t, r.Open(context.Background(), 9000, netbridge.ProtocolTCP))
	gateway.Refuse(errRefusal)

	err := r.Close(context.Background(), 9000, netbridge.ProtocolTCP)

	require.ErrorIs(t, err, errRefusal)
	assert.False(t, r.IsOpen(9000))
}

func TestRouter_LooksForARouterUntilThereIsOne(
	t *testing.T,
) {
	gateway := &mocks.Router{}
	answers := [][]strategies.Strategy{nil, {gateway}}
	r := router.New(func(context.Context) []strategies.Strategy {
		answer := answers[0]
		answers = answers[1:]
		return answer
	}, time.Hour, newClock().now)

	require.ErrorIs(t, r.Open(context.Background(), 9000, netbridge.ProtocolTCP), router.ErrRefused)
	require.NoError(t, r.Open(context.Background(), 9000, netbridge.ProtocolTCP))
	require.NoError(t, r.Open(context.Background(), 9001, netbridge.ProtocolTCP))

	assert.Equal(t, []string{"open 9000 tcp for 1h0m0s", "open 9001 tcp for 1h0m0s"}, gateway.Asked())
}
