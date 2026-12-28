package daemon_test

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/cli/daemon"
	"github.com/rabbytesoftware/quiver.core/internal/cli/testutil"
	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
)

const (
	accepted = `{"success":true,"data":{"pid":1,"exe":"/q/quiver"}}`
	refused  = `{"success":false,"error":"no stop function"}`
)

func newStopping(
	t *testing.T,
	recorded string,
) *daemon.Manager {
	t.Helper()
	m, _ := newManager(t, nil)
	m.HomeLock = filepath.Join(filepath.Dir(m.PIDFile), "core.lock")
	require.NoError(t, os.WriteFile(m.PIDFile, []byte(recorded), 0o600))
	return m
}

func hold(
	t *testing.T,
	m *daemon.Manager,
) {
	t.Helper()
	held, err := filelock.TryHold(m.HomeLock)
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
	*daemon.Manager,
) {
}

func holdNoLonger(
	t *testing.T,
	m *daemon.Manager,
) {
	t.Helper()
	held, err := filelock.TryHold(m.HomeLock)
	require.NoError(t, err)
	require.NoError(t, held.Close())
}

func holdAnotherHome(
	t *testing.T,
	m *daemon.Manager,
) {
	t.Helper()
	hold(t, m)
	m.Home = t.TempDir()
}

func TestStop_AsksOnlyTheCoreTheCLIStarted(
	t *testing.T,
) {
	own := strconv.Itoa(os.Getpid())
	shutdown := []string{"POST /v0/system/shutdown"}
	tests := map[string]struct {
		recorded string
		home     func(
			t *testing.T,
			m *daemon.Manager,
		)
		status int
		body   string
		asked  []string
		stays  bool
		says   string
	}{
		"started by the CLI":      {recorded: own, home: hold, status: http.StatusOK, body: accepted, asked: shutdown, says: "<nil>"},
		"somebody else's":         {recorded: "1", home: hold, status: http.StatusOK, body: accepted, asked: []string{}, says: "<nil>"},
		"no number":               {recorded: "what", home: hold, status: http.StatusOK, body: accepted, asked: []string{}, says: "<nil>"},
		"an earlier version":      {recorded: "77", home: nobody, status: http.StatusOK, body: accepted, asked: []string{}, stays: true, says: "isn't stopped; if process 77 is Core, end it"},
		"it held it once":         {recorded: "what", home: holdNoLonger, status: http.StatusOK, body: accepted, asked: []string{}, stays: true, says: daemon.ErrEarlierCore.Error()},
		"another home's":          {recorded: own, home: holdAnotherHome, status: http.StatusOK, body: accepted, asked: []string{}, stays: true, says: "<nil>"},
		"it refuses to shut down": {recorded: own, home: hold, status: http.StatusUnprocessableEntity, body: refused, asked: shutdown, stays: true, says: "no stop function"},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			m := newStopping(t, tc.recorded)
			asked := answerShutdown(t, m.Socket, tc.status, tc.body)
			tc.home(t, m)

			err := m.Stop(t.Context())

			assert.Contains(t, fmt.Sprint(err), tc.says)
			assert.Equal(t, tc.asked, *asked)
			_, err = os.Stat(m.PIDFile)
			assert.Equal(t, tc.stays, err == nil)
		})
	}
}

func TestStop_CoreHasJustEnded_SaysNothing(
	t *testing.T,
) {
	m := newStopping(t, "77")

	require.NoError(t, m.Stop(t.Context()))
	assert.True(t, m.HasStarted())
}

func TestStop_NothingListens_KeepsTheNumber(
	t *testing.T,
) {
	m := newStopping(t, strconv.Itoa(os.Getpid()))
	hold(t, m)

	assert.ErrorContains(t, m.Stop(t.Context()), "daemon: stop: ")
	assert.True(t, m.HasStarted())
}

func TestForgetUnlessHeld_NobodyRunsCore_RemovesTheLeftOver(
	t *testing.T,
) {
	m := newStopping(t, "1")
	require.NoError(t, m.ForgetUnlessHeld())
	assert.False(t, m.HasStarted())

	m = newStopping(t, "1")
	m.HomeLock = filepath.Join(t.TempDir(), "missing", "core.lock")
	require.NoError(t, m.ForgetUnlessHeld())
	assert.False(t, m.HasStarted())
}

func TestForgetUnlessHeld_CoreHoldsItsHome_NamesItAndChangesNothing(
	t *testing.T,
) {
	m := newStopping(t, "1")
	hold(t, m)

	err := m.ForgetUnlessHeld()

	require.ErrorIs(t, err, daemon.ErrNotAnswering)
	assert.ErrorContains(t, err, "(process "+strconv.Itoa(os.Getpid())+")")
	assert.True(t, m.HasStarted())
}

func TestForgetUnlessHeld_TheHolderIsNotNamed(
	t *testing.T,
) {
	m := newStopping(t, "1")
	hold(t, m)
	require.NoError(t, os.Truncate(m.HomeLock, 0))

	assert.Equal(t, daemon.ErrNotAnswering, m.ForgetUnlessHeld())
}

func TestForgetUnlessHeld_TheLockCannotBeOpened_Fails(
	t *testing.T,
) {
	m := newStopping(t, "1")
	m.HomeLock = t.TempDir()

	assert.ErrorContains(t, m.ForgetUnlessHeld(), "daemon: who runs Core: ")
	assert.True(t, m.HasStarted())
}

func TestForgetUnlessHeld_TheNumberCannotBeRemoved_Fails(
	t *testing.T,
) {
	testutil.RequireUnprivileged(t)
	m := newStopping(t, "1")
	folder := filepath.Dir(m.PIDFile)
	hold(t, m)
	m.HomeLock = filepath.Join(t.TempDir(), "core.lock")
	require.NoError(t, os.Chmod(folder, 0o500))
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })

	assert.ErrorContains(t, m.ForgetUnlessHeld(), "daemon: remove pid file: ")
}

func TestHasStarted_CoreLivesInAnotherHomeThanTheSocket_NobodysToStop(
	t *testing.T,
) {
	user, elsewhere := t.TempDir(), t.TempDir()
	t.Setenv("HOME", user)
	t.Setenv("USERPROFILE", user)
	t.Setenv("QUIVER_HOME", elsewhere)
	m, err := daemon.NewManager()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(m.PIDFile, []byte("1"), 0o600))
	require.Equal(t, elsewhere, filepath.Dir(m.PIDFile))
	assert.False(t, m.HasStarted())

	t.Setenv("QUIVER_HOME", filepath.Join(user, ".quiver"))
	require.NoError(t, os.MkdirAll(filepath.Join(user, ".quiver"), 0o700))
	m, err = daemon.NewManager()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(m.PIDFile, []byte("1"), 0o600))
	assert.True(t, m.HasStarted())
}
