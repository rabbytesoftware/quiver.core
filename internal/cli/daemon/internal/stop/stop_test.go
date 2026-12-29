package stop_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/cli/daemon/internal/stop"
	"github.com/rabbytesoftware/quiver.core/internal/cli/testutil"
	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
)

const (
	accepted = `{"success":true,"data":{"pid":1,"exe":"/q/quiver"}}`
	refused  = `{"success":false,"error":"no stop function"}`
)

type home struct {
	socket  string
	lock    string
	pidFile string
	isLive  bool
}

func newHome(
	t *testing.T,
	recorded string,
) *home {
	t.Helper()
	dir := testutil.SocketDir(t)
	h := &home{
		socket:  filepath.Join(dir, "quiver.sock"),
		lock:    filepath.Join(dir, "core.lock"),
		pidFile: filepath.Join(dir, "quiver.pid"),
	}
	require.NoError(t, os.WriteFile(h.pidFile, []byte(recorded), 0o600))
	return h
}

func (h *home) stop(
	ctx context.Context,
) error {
	return stop.Stop(ctx, h.socket, h.lock, h.pidFile, h.readPID, func() bool { return h.isLive })
}

func (h *home) readPID() (int, error) {
	raw, err := os.ReadFile(h.pidFile)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(raw)))
}

func (h *home) isRecorded() bool {
	_, err := os.Stat(h.pidFile)
	return err == nil
}

func hold(
	t *testing.T,
	h *home,
) {
	t.Helper()
	held, err := filelock.TryHold(h.lock)
	require.NoError(t, err)
	t.Cleanup(func() { _ = held.Close() })
}

func answerShutdown(
	t *testing.T,
	socket string,
	status int,
	body string,
) *[]string {
	t.Helper()
	asked := &[]string{}
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		*asked = append(*asked, r.Method+" "+r.URL.Path)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	return asked
}

func nobody(
	*testing.T,
	*home,
) {
}

func holdNoLonger(
	t *testing.T,
	h *home,
) {
	t.Helper()
	held, err := filelock.TryHold(h.lock)
	require.NoError(t, err)
	require.NoError(t, held.Close())
}

func TestStop_AsksOnlyTheCoreTheCLIStarted(
	t *testing.T,
) {
	own := strconv.Itoa(os.Getpid())
	shutdown := []string{"POST /v0/system/shutdown"}
	tests := map[string]struct {
		recorded string
		holds    func(
			t *testing.T,
			h *home,
		)
		status int
		body   string
		asked  []string
		stays  bool
		says   string
	}{
		"started by the CLI":      {recorded: own, holds: hold, status: http.StatusOK, body: accepted, asked: shutdown, says: "<nil>"},
		"somebody else's":         {recorded: "1", holds: hold, status: http.StatusOK, body: accepted, asked: []string{}, says: "<nil>"},
		"no number":               {recorded: "what", holds: hold, status: http.StatusOK, body: accepted, asked: []string{}, says: "<nil>"},
		"an earlier version":      {recorded: "77", holds: nobody, status: http.StatusOK, body: accepted, asked: []string{}, stays: true, says: stop.ErrNobodyHolds.Error()},
		"it held it once":         {recorded: "what", holds: holdNoLonger, status: http.StatusOK, body: accepted, asked: []string{}, stays: true, says: stop.ErrNobodyHolds.Error()},
		"it refuses to shut down": {recorded: own, holds: hold, status: http.StatusUnprocessableEntity, body: refused, asked: shutdown, stays: true, says: "no stop function"},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			h := newHome(t, tc.recorded)
			asked := answerShutdown(t, h.socket, tc.status, tc.body)
			tc.holds(t, h)
			h.isLive = true

			err := h.stop(t.Context())

			assert.Contains(t, fmt.Sprint(err), tc.says)
			assert.Equal(t, tc.asked, *asked)
			assert.Equal(t, tc.stays, h.isRecorded())
		})
	}
}

func TestStop_CoreHasJustEnded_SaysNothing(
	t *testing.T,
) {
	h := newHome(t, "77")

	require.NoError(t, h.stop(t.Context()))
	assert.True(t, h.isRecorded())
}

func TestStop_NothingListens_KeepsTheNumber(
	t *testing.T,
) {
	h := newHome(t, strconv.Itoa(os.Getpid()))
	hold(t, h)

	assert.ErrorContains(t, h.stop(t.Context()), "daemon: stop: ")
	assert.True(t, h.isRecorded())
}

func TestForgetUnlessHeld_NobodyRunsCore_RemovesTheLeftOver(
	t *testing.T,
) {
	h := newHome(t, "1")
	require.NoError(t, stop.ForgetUnlessHeld(h.lock, h.pidFile))
	assert.False(t, h.isRecorded())

	h = newHome(t, "1")
	h.lock = filepath.Join(t.TempDir(), "missing", "core.lock")
	require.NoError(t, stop.ForgetUnlessHeld(h.lock, h.pidFile))
	assert.False(t, h.isRecorded())
}

func TestForgetUnlessHeld_TheLockCannotBeOpened_Fails(
	t *testing.T,
) {
	h := newHome(t, "1")
	h.lock = t.TempDir()

	assert.ErrorContains(t, stop.ForgetUnlessHeld(h.lock, h.pidFile), "daemon: who runs Core: ")
	assert.True(t, h.isRecorded())
}

func TestForgetUnlessHeld_TheNumberCannotBeRemoved_Fails(
	t *testing.T,
) {
	testutil.RequireUnprivileged(t)
	h := newHome(t, "1")
	folder := filepath.Dir(h.pidFile)
	hold(t, h)
	h.lock = filepath.Join(t.TempDir(), "core.lock")
	require.NoError(t, os.Chmod(folder, 0o500))
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })

	assert.ErrorContains(t, stop.ForgetUnlessHeld(h.lock, h.pidFile), "daemon: remove pid file: ")
}

func TestForgetUnlessHeld_CoreHoldsItsHome_ChangesNothing(
	t *testing.T,
) {
	h := newHome(t, "1")
	hold(t, h)

	require.ErrorIs(t, stop.ForgetUnlessHeld(h.lock, h.pidFile), stop.ErrHeld)
	assert.True(t, h.isRecorded())
}
