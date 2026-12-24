package router_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/router"
	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

type known struct {
	open, mayBeOpen, due bool
}

func whatIsKnown(
	r router.Router,
) known {
	return known{open: r.IsOpen(9000), mayBeOpen: r.MayBeOpen(9000), due: r.IsDue(9000)}
}

func TestLease_IsCountedFromWhatTheRouterGranted(
	t *testing.T,
) {
	at, gateway := newClock(), &mocks.Router{}
	gateway.Grant(20 * time.Minute)
	r := router.New(found(gateway), time.Hour, at.now)

	require.NoError(t, r.Open(t.Context(), 9000, tcp))
	assert.Equal(t, known{open: true, mayBeOpen: true}, whatIsKnown(r))

	at.pass(10 * time.Minute)
	assert.Equal(t, known{open: true, mayBeOpen: true, due: true}, whatIsKnown(r), "half of what was granted, not of what was asked")

	at.pass(10 * time.Minute)
	assert.Equal(t, known{mayBeOpen: true, due: true}, whatIsKnown(r), "a port from before this Core lasts at most what is asked")

	at.pass(40 * time.Minute)
	assert.Equal(t, known{due: true}, whatIsKnown(r))
}

func TestLease_ARefusedRenewalIsTriedAgainInHalfOfWhatIsLeft(
	t *testing.T,
) {
	at, gateway := newClock(), &mocks.Router{}
	r := router.New(found(gateway), time.Hour, at.now)
	require.NoError(t, r.Open(t.Context(), 9000, tcp))
	gateway.Refuse(errRefusal)
	at.pass(30 * time.Minute)

	require.Error(t, r.Open(t.Context(), 9000, tcp))
	assert.Equal(t, known{open: true, mayBeOpen: true}, whatIsKnown(r), "the first lease still has half an hour")

	at.pass(15 * time.Minute)
	assert.Equal(t, known{open: true, mayBeOpen: true, due: true}, whatIsKnown(r))

	at.pass(15 * time.Minute)
	assert.Equal(t, known{due: true}, whatIsKnown(r))
}

func TestLease_OfAPortThatWasNeverOpened(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		refusal error
		want    known
	}{
		{name: "refused", refusal: errRefusal, want: known{}},
		{name: "not answered", refusal: fmt.Errorf("%w: %w", strategies.ErrInDoubt, errRefusal), want: known{mayBeOpen: true}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			at, gateway := newClock(), &mocks.Router{}
			gateway.Refuse(tc.refusal)
			r := router.New(found(gateway), time.Hour, at.now)
			assert.Equal(t, known{mayBeOpen: true, due: true}, whatIsKnown(r), "the Core before this one may have opened it")
			r.Clear(9000)
			assert.Equal(t, known{due: true}, whatIsKnown(r))

			require.Error(t, r.Open(t.Context(), 9000, tcp))

			assert.Equal(t, tc.want, whatIsKnown(r))
			at.pass(30 * time.Minute)
			assert.True(t, r.IsDue(9000))
			at.pass(30 * time.Minute)
			assert.False(t, r.MayBeOpen(9000))
		})
	}
}

func TestLease_ThatTheRouterMovedToAnotherPort_IsOver(
	t *testing.T,
) {
	at, gateway := newClock(), &mocks.Router{}
	r := router.New(found(gateway), time.Hour, at.now)
	require.NoError(t, r.Open(t.Context(), 9000, tcp))
	gateway.Refuse(strategies.ErrOtherPort)

	require.Error(t, r.Open(t.Context(), 9000, tcp))

	assert.False(t, r.IsOpen(9000))
}

func TestLease_OfAPortThatCannotBeClosed(
	t *testing.T,
) {
	at, gateway := newClock(), &mocks.Router{}
	gateway.Refuse(errRefusal)
	r := router.New(found(gateway), time.Hour, at.now)

	require.Error(t, r.Close(t.Context(), 9000, tcp))
	assert.Equal(t, known{mayBeOpen: true, due: true}, whatIsKnown(r), "it is asked again at the next look")

	at.pass(30 * time.Minute)
	require.Error(t, r.Close(t.Context(), 9000, tcp))
	assert.Equal(t, known{mayBeOpen: true, due: true}, whatIsKnown(r))

	at.pass(30 * time.Minute)
	assert.Equal(t, known{due: true}, whatIsKnown(r), "its lease is over")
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

func TestLease_OfAPortThatIsNotClosed_IsSearchedForOnce(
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

func TestLease_OfAPortThatIsNotClosed_WithoutARouterIsSearchedForAgain(
	t *testing.T,
) {
	at, searches := newClock(), 0
	r := router.New(searched(&searches), time.Hour, at.now)

	require.NotErrorIs(t, r.Close(t.Context(), 9000, tcp), router.ErrRefusedAgain)
	require.ErrorIs(t, r.Close(t.Context(), 9000, tcp), router.ErrRefusedAgain)

	assert.Equal(t, 2, searches)
}

func TestLease_ThatWasGrantedAgain_StartsAnew(
	t *testing.T,
) {
	at, gateway := newClock(), &mocks.Router{}
	r := router.New(found(gateway), time.Hour, at.now)
	gateway.Refuse(errRefusal)
	require.Error(t, r.Close(t.Context(), 9000, tcp))
	gateway.Refuse(nil)
	require.NoError(t, r.Open(t.Context(), 9000, tcp))
	gateway.Refuse(errRefusal)

	require.NotErrorIs(t, r.Close(t.Context(), 9000, tcp), router.ErrRefusedAgain)
}
