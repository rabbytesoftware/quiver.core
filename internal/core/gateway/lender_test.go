package gateway_test

import (
	"io"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/gateway"
)

func newLender(
	t *testing.T,
) *gateway.Lender {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	lender := gateway.NewLender(listener)
	t.Cleanup(func() { _ = lender.Close() })
	return lender
}

func dial(
	t *testing.T,
	listener net.Listener,
) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestLender_WhatIsLentTakesConnectionsUntilItIsReturned(
	t *testing.T,
) {
	lender := newLender(t)
	lent := lender.Lend()
	first := dial(t, lent)

	taken, err := lent.Accept()
	require.NoError(t, err)
	require.NoError(t, lent.Close())
	require.NoError(t, lent.Close())
	_, refused := lent.Accept()
	second := dial(t, lender)
	own, ownErr := lender.Accept()

	require.NoError(t, ownErr)
	assert.Equal(t, first.LocalAddr().String(), taken.RemoteAddr().String())
	assert.Equal(t, second.LocalAddr().String(), own.RemoteAddr().String())
	assert.ErrorIs(t, refused, net.ErrClosed)
	require.NoError(t, taken.Close())
	require.NoError(t, own.Close())
}

func TestLender_ReturningEndsAnAcceptThatWaits(
	t *testing.T,
) {
	lent := newLender(t).Lend()
	ended := make(chan error, 1)
	go func() {
		_, err := lent.Accept()
		ended <- err
	}()

	require.NoError(t, lent.Close())

	assert.ErrorIs(t, <-ended, net.ErrClosed)
}

func TestLender_CloseEndsWhatWasNotTaken(
	t *testing.T,
) {
	lender := newLender(t)
	lent := lender.Lend()
	require.NoError(t, lent.Close())
	_, err := lent.Accept()
	require.ErrorIs(t, err, net.ErrClosed)
	left := dial(t, lender)

	require.NoError(t, lender.Close())
	require.NoError(t, lender.Close())

	_, readErr := left.Read(make([]byte, 1))
	assert.Error(t, readErr)
	assert.NotErrorIs(t, readErr, io.ErrNoProgress)
	_, err = lender.Accept()
	assert.ErrorIs(t, err, net.ErrClosed)
}

func TestLender_CloseWithoutAnyAccept(
	t *testing.T,
) {
	lender := newLender(t)

	require.NoError(t, lender.Close())

	_, err := net.Dial("tcp", lender.Addr().String())
	assert.Error(t, err)
}
