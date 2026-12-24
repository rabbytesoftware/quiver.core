package ws_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ws "github.com/rabbytesoftware/quiver.core/internal/api/ws"
)

type streamed struct {
	left chan struct{}
	done chan struct{}
}

func (s *streamed) serve(
	t *testing.T,
	write func(send func(data []byte) bool) bool,
) *websocket.Conn {
	t.Helper()
	s.left = make(chan struct{})
	s.done = make(chan struct{})
	r := gin.New()
	r.GET("/stream", func(
		c *gin.Context,
	) {
		defer close(s.done)
		ws.Stream(c, func() { close(s.left) }, write)
	})
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return wsDial(t, srv, "/stream")
}

func TestStream_Completed_SendsEverythingThenCloses(
	t *testing.T,
) {
	s := &streamed{}
	conn := s.serve(t, func(
		send func(
			data []byte,
		) bool,
	) bool {
		return send([]byte("one")) && send([]byte("two"))
	})

	for _, want := range []string{"one", "two"} {
		_, got, err := conn.ReadMessage()
		require.NoError(t, err)
		assert.Equal(t, want, string(got))
	}
	_, _, err := conn.ReadMessage()
	assert.Equal(t, &websocket.CloseError{Code: websocket.CloseNormalClosure, Text: "completed"}, err)
	<-s.done
	<-s.left
}

func TestStream_CutShort_ClosesWithoutSayingItCompleted(
	t *testing.T,
) {
	s := &streamed{}
	conn := s.serve(t, func(
		func(
			data []byte,
		) bool,
	) bool {
		return false
	})

	_, _, err := conn.ReadMessage()

	require.Error(t, err)
	assert.False(t, websocket.IsCloseError(err, websocket.CloseNormalClosure))
	<-s.done
}

func TestStream_ClientLeaves_StopsWriting(
	t *testing.T,
) {
	s := &streamed{}
	conn := s.serve(t, func(
		send func(
			data []byte,
		) bool,
	) bool {
		for send([]byte("again")) {
		}
		return false
	})

	require.NoError(t, conn.Close())

	<-s.left
	<-s.done
}

func TestStream_NotAnUpgrade_IsRefused(
	t *testing.T,
) {
	r := gin.New()
	r.GET("/stream", func(
		c *gin.Context,
	) {
		ws.Stream(c, nil, nil)
	})
	w := httptest.NewRecorder()

	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/stream", nil))

	assert.Equal(t, http.StatusBadRequest, w.Code)
}
