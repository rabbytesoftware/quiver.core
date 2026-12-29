package starting_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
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
	notice := starting.GiveLocal(listener, "wait", "0f8b", usecases.NewSystemUsecase(stop, "0f8b"))

	_, health := ask(t, listener, http.MethodGet, "/v0/health")
	notice.Say("another reason")
	_, later := ask(t, listener, http.MethodGet, "/v0/health")
	status, gone := ask(t, listener, http.MethodPost, "/v0/system/shutdown")
	require.NoError(t, notice.End(t.Context()))

	assert.JSONEq(t, `{"status":"starting","reason":"wait","started_by":"0f8b"}`, health)
	assert.JSONEq(t, `{"status":"starting","reason":"another reason","started_by":"0f8b"}`, later)
	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, gone, `"started_by":"0f8b"`)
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

func TestNotice_NobodyListens_SaysNothingAndEnds(
	t *testing.T,
) {
	var notice starting.Notice

	notice.Say("wait")

	assert.NoError(t, notice.End(t.Context()))
}

type announced struct {
	net.Listener
	accepted chan struct{}
	closed   chan struct{}
	close    func()
}

func (a announced) Accept() (net.Conn, error) {
	conn, err := a.Listener.Accept()
	if err == nil {
		a.accepted <- struct{}{}
	}
	return conn, err
}

func (a announced) Close() error {
	defer a.close()
	return a.Listener.Close()
}

func TestNotice_ARequestThatArrivesWhileItEnds_IsStillTaken(
	t *testing.T,
) {
	closed := make(chan struct{})
	listener := announced{
		Listener: listen(t),
		accepted: make(chan struct{}, 1),
		closed:   closed,
		close:    sync.OnceFunc(func() { close(closed) }),
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	notice := starting.GiveLocal(listener, "wait", "", usecases.NewSystemUsecase(stop, ""))
	conn, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	<-listener.accepted
	ended := make(chan error, 1)
	go func() { ended <- notice.End(t.Context()) }()
	<-listener.closed

	_, err = io.WriteString(conn, "POST /v0/system/shutdown HTTP/1.1\r\nHost: quiver\r\nContent-Length: 0\r\n\r\n")
	require.NoError(t, err)
	answer, err := io.ReadAll(conn)

	require.NoError(t, err)
	assert.Contains(t, string(answer), "200 OK")
	require.NoError(t, <-ended)
	assert.ErrorIs(t, ctx.Err(), context.Canceled)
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

func TestNotice_TheListenerFails_IsReported(
	t *testing.T,
) {
	closed := make(chan struct{})
	listener := broken{Listener: listen(t), close: sync.OnceFunc(func() { close(closed) })}
	notice := starting.Give(listener, "wait")
	<-closed

	assert.Equal(t, "broken", notice.End(t.Context()).Error())
}
