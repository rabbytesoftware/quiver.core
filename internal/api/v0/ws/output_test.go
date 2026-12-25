package ws_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/mocks"
	ws "github.com/rabbytesoftware/quiver.core/internal/api/v0/ws"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type followed struct {
	parts chan string
	err   error
	ctx   context.Context
	ns    domain.Namespace
	lines int
	fail  error
}

func (f *followed) follow(
	ctx context.Context,
	ns domain.Namespace,
	method string,
	lines int,
) (models.OutputFeed, error) {
	f.ctx, f.ns, f.lines = ctx, ns, lines
	return models.OutputFeed{
		Method: method, ExecutionID: "run-1", Text: f.parts, Err: func() error { return f.err },
	}, f.fail
}

func followServer(
	t *testing.T,
	f *followed,
) string {
	t.Helper()
	r := gin.New()
	r.UseRawPath = true
	r.UnescapePathValues = true
	r.GET("/v0/runtime/:ns/output", ws.NewHandler(ws.WithOutput(&mocks.OutputService{FollowFn: f.follow})).Output)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return "ws" + srv.URL[len("http"):] + "/v0/runtime/github.com%2Fuser%2Frepo/output"
}

func follow(
	t *testing.T,
	url string,
) *websocket.Conn {
	t.Helper()
	conn, resp, err := websocket.DefaultDialer.Dial(url, nil)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	return conn
}

func readText(
	t *testing.T,
	conn *websocket.Conn,
) string {
	t.Helper()
	_, data, err := conn.ReadMessage()
	require.NoError(t, err)
	return string(data)
}

func TestOutput_FollowsARunToItsEnd(
	t *testing.T,
) {
	f := &followed{parts: make(chan string)}
	conn := follow(t, followServer(t, f)+"?tail=9")
	defer func() { _ = conn.Close() }()

	f.parts <- "one\n"
	first := readText(t, conn)
	f.parts <- "two\n"
	second := readText(t, conn)
	close(f.parts)
	last := readText(t, conn)
	_, _, closed := conn.ReadMessage()

	assert.JSONEq(t, `{"event":"output","method":"execute","execution_id":"run-1","text":"one\n"}`, first)
	assert.JSONEq(t, `{"event":"output","method":"execute","execution_id":"run-1","text":"two\n"}`, second)
	assert.JSONEq(t, `{"event":"ended","method":"execute","execution_id":"run-1"}`, last)
	assert.True(t, websocket.IsCloseError(closed, websocket.CloseNormalClosure))
	assert.Equal(t, domain.Namespace("github.com/user/repo"), f.ns)
	assert.Equal(t, 9, f.lines)
}

func TestOutput_CoreStops_NeverSaysTheRunEnded(
	t *testing.T,
) {
	f := &followed{parts: make(chan string), err: context.Canceled}
	conn := follow(t, followServer(t, f))
	defer func() { _ = conn.Close() }()

	close(f.parts)

	_, _, err := conn.ReadMessage()
	require.Error(t, err)
	assert.False(t, websocket.IsCloseError(err, websocket.CloseNormalClosure))
}

func TestOutput_ClientLeaves_StopsFollowing(
	t *testing.T,
) {
	f := &followed{parts: make(chan string)}
	conn := follow(t, followServer(t, f))
	f.parts <- "one\n"

	require.NoError(t, conn.Close())

	<-f.ctx.Done()
	close(f.parts)
}

func TestOutput_NothingToFollow_AnswersBeforeTheUpgrade(
	t *testing.T,
) {
	url := followServer(t, &followed{fail: apperrors.ErrOutputNotFound})

	_, resp, err := websocket.DefaultDialer.Dial(url, nil)

	require.ErrorIs(t, err, websocket.ErrBadHandshake)
	defer func() { _ = resp.Body.Close() }()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), `"code":"output_not_found"`)
}
