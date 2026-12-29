package server_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/starting/internal/server"
)

func listen(
	t *testing.T,
) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	return listener
}

func get(
	t *testing.T,
	listener net.Listener,
) {
	t.Helper()
	response, err := http.Get("http://" + listener.Addr().String())
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	assert.True(t, response.Close, "the next request goes to Core itself")
}

func TestServer_AnswersUntilItEnds(
	t *testing.T,
) {
	listener := listen(t)
	serving := server.Serve(listener, http.NotFoundHandler())
	get(t, listener)

	require.NoError(t, serving.End(t.Context()))

	_, err := net.Dial("tcp", listener.Addr().String())
	assert.Error(t, err)
}

func TestServer_ItsTimeIsUp_EndsAnyway(
	t *testing.T,
) {
	listener := listen(t)
	serving := server.Serve(listener, http.NotFoundHandler())
	silent, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = silent.Close() })
	get(t, listener)
	over, cancel := context.WithCancel(t.Context())
	cancel()

	assert.ErrorIs(t, serving.End(over), context.Canceled)
}

type broken struct {
	net.Listener
	close func()
}

var errBroken = errors.New("broken")

func (b broken) Accept() (net.Conn, error) {
	return nil, errBroken
}

func (b broken) Close() error {
	b.close()
	return net.ErrClosed
}

func TestServer_TheListenerFails_IsReported(
	t *testing.T,
) {
	closed := make(chan struct{})
	listener := broken{Listener: listen(t), close: sync.OnceFunc(func() { close(closed) })}
	serving := server.Serve(listener, http.NotFoundHandler())
	<-closed

	assert.Equal(t, "broken", serving.End(t.Context()).Error())
}
