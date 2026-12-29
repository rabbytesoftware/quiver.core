package daemon_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/cli/daemon"
	"github.com/rabbytesoftware/quiver.core/internal/cli/testutil"
	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
	"github.com/rabbytesoftware/quiver.core/internal/core/gateway"
)

const (
	accepted     = `{"success":true,"data":{"pid":1,"exe":"/q/quiver"}}`
	refused      = `{"success":false,"error":"no stop function"}`
	waitsForHome = `{"status":"starting","reason":"the home is held"}`
)

func listenUnix(t *testing.T, socket string) net.Listener {
	t.Helper()
	ln, err := net.Listen("unix", socket)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	return ln
}

func newManager(
	t *testing.T,
	start func() (int, error),
) (*daemon.Manager, string) {
	t.Helper()
	dir := testutil.SocketDir(t)
	socket := filepath.Join(dir, "quiver.sock")
	m := &daemon.Manager{
		Socket:      socket,
		Home:        dir,
		PIDFile:     filepath.Join(dir, "quiver.pid"),
		Start:       start,
		BootTimeout: 2 * time.Second,
	}
	return m, socket
}

// ─── IsLive ──────────────────────────────────────────────────────────────────

func TestIsLive_FalseWhenNoSocket(t *testing.T) {
	m, _ := newManager(t, nil)
	assert.False(t, m.IsLive())
}

func TestIsLive_TrueWhenListening(t *testing.T) {
	m, socket := newManager(t, nil)
	listenUnix(t, socket)
	assert.True(t, m.IsLive())
}

func TestIsLive_FalseWhenSocketFileIsStale(t *testing.T) {
	m, socket := newManager(t, nil)
	ln := listenUnix(t, socket)
	_ = ln.Close()
	assert.False(t, m.IsLive())
}

// ─── Ensure ──────────────────────────────────────────────────────────────────

func TestEnsure_NoopWhenAlreadyLive(
	t *testing.T,
) {
	started := false
	m, socket := newManager(t, func() (int, error) { started = true; return 0, nil })
	answerReady(t, socket)

	require.NoError(t, m.Ensure(context.Background()))
	assert.False(t, started, "Start must not run when the socket is live")
}

func TestEnsure_BootsAndWaitsForSocket(
	t *testing.T,
) {
	var m *daemon.Manager
	var socket string
	m, socket = newManager(t, func() (int, error) {
		go func() {
			time.Sleep(100 * time.Millisecond)
			answerReady(t, socket)
		}()
		return 4242, nil
	})

	require.NoError(t, m.Ensure(context.Background()))
	assert.True(t, m.IsLive())

	pid, err := m.ReadPID()
	require.NoError(t, err)
	assert.Equal(t, 4242, pid)
}

func TestEnsure_BootFailureIncludesDaemonStderr(t *testing.T) {
	testutil.RequireUnix(t)

	m, _ := newManager(t, func() (int, error) { return 0, nil })
	m.BootTimeout = 300 * time.Millisecond
	m.CaptureStderr = func() string { return "bind: invalid argument" }

	err := m.Ensure(context.Background())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bind: invalid argument",
		"the daemon's own failure must reach the user, not just a timeout")
}

func TestBootFailure_EmptyStderrFallsBackToTimeout(t *testing.T) {
	testutil.RequireUnix(t)

	m, _ := newManager(t, func() (int, error) { return 0, nil })
	m.BootTimeout = 200 * time.Millisecond
	m.CaptureStderr = func() string { return "   \n  " }

	err := m.Ensure(context.Background())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not live after")
}

func TestEnsure_TimesOutWhenDaemonNeverListens(t *testing.T) {
	m, _ := newManager(t, func() (int, error) { return 1, nil })
	m.BootTimeout = 300 * time.Millisecond

	err := m.Ensure(context.Background())
	assert.Error(t, err)
}

func TestEnsure_StartFailureErrors(t *testing.T) {
	m, _ := newManager(t, func() (int, error) { return 0, os.ErrPermission })

	err := m.Ensure(context.Background())
	assert.Error(t, err)
}

func TestEnsure_ContextCancelAborts(t *testing.T) {
	m, _ := newManager(t, func() (int, error) { return 1, nil })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := m.Ensure(ctx)
	assert.Error(t, err)
}

func TestEnsure_SecondCallerWaitsForBootInProgress(
	t *testing.T,
) {
	m, socket := newManager(t, func() (int, error) {
		t.Fatal("Start must not run while another boot holds the lock")
		return 0, nil
	})

	require.NoError(t, os.WriteFile(m.PIDFile+".lock", []byte("1"), 0o600))
	go func() {
		time.Sleep(150 * time.Millisecond)
		answerReady(t, socket)
	}()

	require.NoError(t, m.Ensure(context.Background()))
	assert.True(t, m.IsLive())
}

func TestEnsure_StaleLockIsReclaimed(
	t *testing.T,
) {
	booted := false
	var m *daemon.Manager
	var socket string
	m, socket = newManager(t, func() (int, error) {
		booted = true
		answerReady(t, socket)
		return 99, nil
	})
	m.BootTimeout = 400 * time.Millisecond

	require.NoError(t, os.WriteFile(m.PIDFile+".lock", []byte("1"), 0o600))
	old := time.Now().Add(-time.Hour)
	require.NoError(t, os.Chtimes(m.PIDFile+".lock", old, old))

	require.NoError(t, m.Ensure(context.Background()))
	assert.True(t, booted)
}

func TestReadPID_MissingFileErrors(t *testing.T) {
	m, _ := newManager(t, nil)
	_, err := m.ReadPID()
	assert.Error(t, err)
}

// ─── defaults ────────────────────────────────────────────────────────────────

func TestNewManager_DefaultPaths(t *testing.T) {
	m, err := daemon.NewManager()
	require.NoError(t, err)
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	assert.Equal(t, gateway.LocalSocket(filepath.Join(home, ".quiver")), m.Socket)
	assert.Contains(t, m.PIDFile, "quiver.pid")
	assert.NotNil(t, m.Start)
	assert.Greater(t, m.BootTimeout, time.Second)
}

// ─── coverage: remaining branches ────────────────────────────────────────────

func TestMain(m *testing.M) {
	// When startSelf re-executes this test binary with the "daemon" arg,
	// behave as a short-lived fake daemon instead of re-running the suite.
	if os.Getenv("QUIVER_TEST_DAEMON_HELPER") == "1" &&
		len(os.Args) > 1 && os.Args[len(os.Args)-1] == "daemon" {
		if msg := os.Getenv("QUIVER_TEST_DAEMON_STDERR"); msg != "" {
			fmt.Fprintln(os.Stderr, msg)
		}
		time.Sleep(50 * time.Millisecond)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestNewManager_NoHomeErrors(t *testing.T) {
	testutil.RequireUnix(t)

	t.Setenv("HOME", "")
	_, err := daemon.NewManager()
	assert.Error(t, err)
}

func TestStartSelf_ForksDetachedProcess(t *testing.T) {
	t.Setenv("QUIVER_TEST_DAEMON_HELPER", "1")
	m, err := daemon.NewManager()
	require.NoError(t, err)

	pid, err := m.Start()
	require.NoError(t, err)
	assert.Greater(t, pid, 0)
}

// TestStartSelf_ChildStderrReachesCaptureStderr forks an actual child
// process (the test binary re-executed with "daemon", same as
// TestStartSelf_ForksDetachedProcess) that writes to stderr and exits, then
// asserts the real fork -> real fd 2 -> CaptureStderr path delivers what the
// child wrote.
//
// This is the wiring assertion Item 2 asks for. It fails if the wiring is
// removed — e.g. reverting startSelf to write into an in-process buffer
// instead of the child's real stderr file would leave CaptureStderr with
// nothing to read, and Eventually below would time out instead of observing
// the child's text.
func TestStartSelf_ChildStderrReachesCaptureStderr(t *testing.T) {
	t.Setenv("QUIVER_TEST_DAEMON_HELPER", "1")
	t.Setenv("QUIVER_TEST_DAEMON_STDERR", "bind: address already in use")

	m, err := daemon.NewManager()
	require.NoError(t, err)

	pid, err := m.Start()
	require.NoError(t, err)
	assert.Greater(t, pid, 0)
	require.NotNil(t, m.CaptureStderr, "startSelf must wire CaptureStderr to the forked child's stderr")

	var got string
	require.Eventually(t, func() bool {
		got = m.CaptureStderr()

		return strings.Contains(got, "bind: address already in use")
	}, 2*time.Second, 10*time.Millisecond, "CaptureStderr never observed the real child's stderr")
}

func TestEnsure_LockDirUnwritableErrors(t *testing.T) {
	dir := t.TempDir()
	readonly := filepath.Join(dir, "ro")
	require.NoError(t, os.MkdirAll(readonly, 0o500))
	t.Cleanup(func() { _ = os.Chmod(readonly, 0o700) })

	m := &daemon.Manager{
		Socket:      filepath.Join(dir, "quiver.sock"),
		PIDFile:     filepath.Join(readonly, "sub", "quiver.pid"),
		Start:       func() (int, error) { return 1, nil },
		BootTimeout: 300 * time.Millisecond,
	}
	assert.Error(t, m.Ensure(context.Background()))
}

func TestEnsure_LockPathIsDirectoryErrors(t *testing.T) {
	m, _ := newManager(t, func() (int, error) { return 1, nil })
	require.NoError(t, os.MkdirAll(m.PIDFile+".lock", 0o750))

	assert.Error(t, m.Ensure(context.Background()))
}

func TestManager_RecordPID_ReplacesTheRecordedPID(t *testing.T) {
	m, _ := newManager(t, nil)
	require.NoError(t, os.WriteFile(m.PIDFile, []byte("111"), 0o600))

	require.NoError(t, m.RecordPID(222))

	pid, err := m.ReadPID()
	require.NoError(t, err)
	assert.Equal(t, 222, pid)
}

func TestManager_RecordPID_UnwritablePIDFileFails(t *testing.T) {
	m, _ := newManager(t, nil)
	m.PIDFile = filepath.Join(t.TempDir(), "missing", "quiver.pid")

	require.Error(t, m.RecordPID(1))
}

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

func TestEnsure_CoreIsStartingForTooLong_SaysSo(
	t *testing.T,
) {
	m, socket := newManager(t, nil)
	m.BootTimeout = 0
	answerHealth(t, socket, func(int32) string { return waitsForHome })

	assert.ErrorIs(t, m.Ensure(t.Context()), daemon.ErrStillStarting)
}

func TestEnsure_CoreNeverAnswers_SaysSo(
	t *testing.T,
) {
	m, socket := newManager(t, nil)
	m.BootTimeout = 0
	holdHealth(t, socket, make(chan struct{}, 1), nil)

	assert.ErrorIs(t, m.Ensure(t.Context()), daemon.ErrNotAnswering)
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
