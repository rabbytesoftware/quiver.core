package starting_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/starting"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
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

func ask(
	t *testing.T,
	listener net.Listener,
	method string,
	path string,
) (int, string) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, "http://"+listener.Addr().String()+path, nil)
	require.NoError(t, err)
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	assert.True(t, response.Close, "the next request goes to Core itself")
	return response.StatusCode, string(body)
}

func TestNotice_AnswersUntilItEnds(
	t *testing.T,
) {
	listener := listen(t)
	notice := starting.Give(listener, "wait")

	healthStatus, health := ask(t, listener, http.MethodGet, "/v0/health")
	otherStatus, other := ask(t, listener, http.MethodPost, "/v0/system/shutdown")
	require.NoError(t, notice.End(t.Context()))

	assert.Equal(t, http.StatusServiceUnavailable, healthStatus)
	assert.JSONEq(t, `{"status":"starting","reason":"wait"}`, health)
	assert.Equal(t, http.StatusServiceUnavailable, otherStatus)
	assert.JSONEq(t, `{"success":false,"error":"Core is starting: wait"}`, other)
	_, err := net.Dial("tcp", listener.Addr().String())
	assert.Error(t, err)
}

func TestNotice_OnTheLocalSocketAShutdownIsTaken(
	t *testing.T,
) {
	listener := listen(t)
	ctx, stop := context.WithCancel(t.Context())
	notice := starting.GiveLocal(listener, "wait", usecases.NewSystemUsecase(stop))

	status, _ := ask(t, listener, http.MethodPost, "/v0/system/shutdown")
	require.NoError(t, notice.End(t.Context()))

	assert.Equal(t, http.StatusOK, status)
	assert.ErrorIs(t, ctx.Err(), context.Canceled)
}

func TestNotice_ItsTimeIsUp_EndsAnyway(
	t *testing.T,
) {
	listener := listen(t)
	notice := starting.Give(listener, "wait")
	silent, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = silent.Close() })
	_, _ = ask(t, listener, http.MethodGet, "/v0/health")
	over, cancel := context.WithCancel(t.Context())
	cancel()

	assert.ErrorIs(t, notice.End(over), context.Canceled)
}

type broken struct {
	net.Listener
	closed chan struct{}
}

var errBroken = errors.New("broken")

func (b broken) Accept() (net.Conn, error) {
	return nil, errBroken
}

func (b broken) Close() error {
	close(b.closed)
	return nil
}

func TestNotice_TheListenerFails_IsReported(
	t *testing.T,
) {
	listener := broken{Listener: listen(t), closed: make(chan struct{})}
	notice := starting.Give(listener, "wait")
	<-listener.closed

	assert.ErrorIs(t, notice.End(t.Context()), errBroken)
}
