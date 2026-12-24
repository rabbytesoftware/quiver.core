package renewal_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/renewal"
)

func TestRenewal_RenewsOnceWhenItStartsAndOncePerTick(
	t *testing.T,
) {
	ticks := make(chan time.Time)
	renewed := make(chan struct{})
	r := renewal.New(
		func(context.Context) { renewed <- struct{}{} },
		func() (<-chan time.Time, func()) { return ticks, func() { close(renewed) } },
	)

	r.Start(context.Background())
	r.Start(context.Background())
	<-renewed
	ticks <- time.Time{}
	<-renewed
	ticks <- time.Time{}
	<-renewed
	require.NoError(t, r.Stop(context.Background()))
	require.NoError(t, r.Stop(context.Background()))

	_, more := <-renewed
	assert.False(t, more, "the ticker is let go, and nothing is renewed after Stop")
}

func TestRenewal_StopsWithItsContext(
	t *testing.T,
) {
	stopped := make(chan struct{})
	r := renewal.New(
		func(context.Context) {},
		func() (<-chan time.Time, func()) { return nil, func() { close(stopped) } },
	)
	ctx, cancel := context.WithCancel(context.Background())

	r.Start(ctx)
	cancel()

	<-stopped
	require.NoError(t, r.Stop(context.Background()))
}

func TestRenewal_StartsAgainAfterStop(
	t *testing.T,
) {
	renewed := make(chan struct{})
	r := renewal.New(
		func(context.Context) { renewed <- struct{}{} },
		func() (<-chan time.Time, func()) { return nil, func() {} },
	)

	r.Start(context.Background())
	<-renewed
	require.NoError(t, r.Stop(context.Background()))
	r.Start(context.Background())
	<-renewed
	require.NoError(t, r.Stop(context.Background()))
}

func TestRenewal_StopWaitsNoLongerThanItsContext(
	t *testing.T,
) {
	renewing, answered := make(chan struct{}), make(chan struct{})
	r := renewal.New(
		func(context.Context) {
			close(renewing)
			<-answered
		},
		func() (<-chan time.Time, func()) { return nil, func() {} },
	)
	r.Start(context.Background())
	<-renewing
	over, cancel := context.WithCancel(context.Background())
	cancel()

	require.ErrorIs(t, r.Stop(over), context.Canceled)
	close(answered)

	require.NoError(t, r.Stop(context.Background()))
}
