package daemon_test

import (
	"context"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const waitsForHome = `{"status":"starting","reason":"the home is held"}`

func answerHealth(
	t *testing.T,
	socket string,
	answer func(asked int32) string,
) {
	t.Helper()
	var asked atomic.Int32
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(
		w http.ResponseWriter,
		_ *http.Request,
	) {
		body := answer(asked.Add(1))
		if body == waitsForHome {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_, _ = w.Write([]byte(body))
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
}

func TestEnsure_CoreIsStarting_GoesOnOnceItIsReady(
	t *testing.T,
) {
	m, socket := newManager(t, nil)
	var last atomic.Int32
	answerHealth(t, socket, func(
		asked int32,
	) string {
		last.Store(asked)
		if asked < 3 {
			return waitsForHome
		}
		return `{"status":"ok"}`
	})

	var said []string
	m.Say = func(
		line string,
	) {
		said = append(said, line)
	}

	require.NoError(t, m.Ensure(t.Context()))

	assert.Equal(t, int32(3), last.Load())
	assert.Equal(t, []string{"Core is still starting: the home is held"}, said)
}

func TestEnsure_CoreIsStarting_SaysWhyWhenItIsGivenUp(
	t *testing.T,
) {
	m, socket := newManager(t, nil)
	ctx, giveUp := context.WithCancel(t.Context())
	defer giveUp()
	answerHealth(t, socket, func(
		asked int32,
	) string {
		if asked > 1 {
			giveUp()
		}
		return waitsForHome
	})

	err := m.Ensure(ctx)

	require.ErrorIs(t, err, context.Canceled)
	assert.ErrorContains(t, err, "the home is held")
}
