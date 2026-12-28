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

	"github.com/rabbytesoftware/quiver.core/internal/cli/daemon"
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

func answerReady(
	t *testing.T,
	socket string,
) {
	t.Helper()
	answerHealth(t, socket, func(int32) string { return `{"status":"ok"}` })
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

	require.NoError(t, m.Ensure(t.Context()))

	assert.Equal(t, int32(3), last.Load())
}

func TestEnsure_CoreIsStarting_EndsWithItsContext(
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
}

func TestEnsure_CoreIsStartingForTooLong_SaysSo(
	t *testing.T,
) {
	m, socket := newManager(t, nil)
	m.BootTimeout = 0
	answerHealth(t, socket, func(int32) string { return waitsForHome })

	assert.ErrorIs(t, m.Ensure(t.Context()), daemon.ErrStillStarting)
}

func TestEnsure_CoreHoldsItsAnswer_IsWaitedFor(
	t *testing.T,
) {
	m, socket := newManager(t, nil)
	m.BootTimeout = time.Hour
	asked, answer := make(chan struct{}), make(chan struct{})
	holdHealth(t, socket, asked, answer)
	ensured := make(chan error, 1)
	go func() { ensured <- m.Ensure(t.Context()) }()

	for range 2 {
		select {
		case <-asked:
		case err := <-ensured:
			t.Fatal("it didn't wait for the answer: ", err)
		}
	}
	close(answer)

	assert.NoError(t, <-ensured)
}

func TestEnsure_CoreNeverAnswers_SaysSo(
	t *testing.T,
) {
	m, socket := newManager(t, nil)
	m.BootTimeout = 0
	holdHealth(t, socket, make(chan struct{}, 1), nil)

	assert.ErrorIs(t, m.Ensure(t.Context()), daemon.ErrNotAnswering)
}

func TestEnsure_CoreAnswersAnythingElse_IsReady(
	t *testing.T,
) {
	for _, body := range []string{"404 page not found", `{"status":"other"}`} {
		t.Run(body, func(
			t *testing.T,
		) {
			assert.NoError(t, ensureOneThatAnswers(t, body))
		})
	}
}

func ensureOneThatAnswers(
	t *testing.T,
	body string,
) error {
	t.Helper()
	m, socket := newManager(t, nil)
	answerHealth(t, socket, func(int32) string { return body })
	return m.Ensure(t.Context())
}

func holdHealth(
	t *testing.T,
	socket string,
	asked chan<- struct{},
	answer <-chan struct{},
) {
	t.Helper()
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		select {
		case asked <- struct{}{}:
		case <-answer:
		case <-r.Context().Done():
		}
		select {
		case <-answer:
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case <-r.Context().Done():
		}
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
}
