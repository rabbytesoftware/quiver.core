package internal

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
	"github.com/rabbytesoftware/quiver.core/internal/core/gateway"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
)

func TestNew_SecondCoreInTheSameFolder_WaitsForTheFirstOne(
	t *testing.T,
) {
	before := slog.Default()
	t.Cleanup(func() { slog.SetDefault(before) })
	folder := t.TempDir()
	first, err := New(t.Context(), "v0.0.0-test", "test-build", WithHomeDir(folder))
	require.NoError(t, err)
	over, cancel := context.WithCancel(t.Context())
	cancel()

	_, refused := New(over, "v0.0.0-test", "test-build", WithHomeDir(folder))
	require.NoError(t, first.Shutdown())
	second, err := New(t.Context(), "v0.0.0-test", "test-build", WithHomeDir(folder))

	require.NoError(t, err)
	require.NoError(t, second.Shutdown())
	require.ErrorIs(t, refused, ErrHomeInUse)
	assert.ErrorContains(t, refused, folder)
}

type waiting struct {
	folder string
	server string
	stop   context.CancelFunc
	ended  chan error
}

func holdFolder(
	t *testing.T,
) string {
	t.Helper()
	before := slog.Default()
	t.Cleanup(func() { slog.SetDefault(before) })
	folder := t.TempDir()
	store, err := paths.StoreAt(folder)
	require.NoError(t, err)
	held, err := filelock.TryHold(filepath.Join(store, paths.HomeLock))
	require.NoError(t, err)
	t.Cleanup(func() { _ = held.Close() })
	return folder
}

func startWaiting(
	t *testing.T,
	scheme string,
) *waiting {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	lender := gateway.NewLender(listener)
	t.Cleanup(func() { _ = lender.Close() })
	ctx, stop := context.WithCancel(t.Context())
	w := &waiting{
		folder: holdFolder(t),
		server: "http://" + listener.Addr().String(),
		stop:   stop,
		ended:  make(chan error, 1),
	}
	go func() {
		_, err := New(ctx, "v0.0.0-test", "test-build", WithHomeDir(w.folder), WithStop(stop), WithStartedBy("0f8b"), WithGateway(lender, scheme))
		w.ended <- err
	}()
	return w
}

func (w *waiting) ask(
	t *testing.T,
	method string,
	path string,
) (int, string) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, w.server+path, nil)
	require.NoError(t, err)
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	return response.StatusCode, string(body)
}

func (w *waiting) untilHeld(
	t *testing.T,
) (int, string) {
	t.Helper()
	for {
		status, body := w.ask(t, http.MethodGet, "/v0/health")
		if strings.Contains(body, homeIsHeld) {
			return status, body
		}
	}
}

func TestNew_WaitingForItsHome_SaysThatItIsStarting(
	t *testing.T,
) {
	w := startWaiting(t, "tcp")

	status, body := w.untilHeld(t)
	other, sentence := w.ask(t, http.MethodGet, "/v0/runtime")
	refused, _ := w.ask(t, http.MethodPost, "/v0/system/shutdown")

	assert.Equal(t, http.StatusServiceUnavailable, status)
	assert.JSONEq(t, `{"status":"starting","reason":"another Core still uses this folder"}`, body)
	assert.Equal(t, http.StatusServiceUnavailable, other)
	assert.Contains(t, sentence, "Core is starting: another Core still uses this folder")
	assert.Equal(t, http.StatusServiceUnavailable, refused, "nobody is paired yet, so nobody ends it over the network")
	w.stop()
	assert.ErrorIs(t, <-w.ended, ErrHomeInUse)
}

func TestNew_WaitingForItsHome_IsEndedByAShutdown(
	t *testing.T,
) {
	w := startWaiting(t, "unix")

	_, _ = w.untilHeld(t)
	status, body := w.ask(t, http.MethodPost, "/v0/system/shutdown")

	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, `"pid":`+strconv.Itoa(os.Getpid()))
	assert.Contains(t, body, `"started_by":"0f8b"`)
	assert.ErrorIs(t, <-w.ended, ErrHomeInUse)
}
