package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/cli/daemon"
	"github.com/rabbytesoftware/quiver.core/internal/cli/testutil"
	"github.com/rabbytesoftware/quiver.core/internal/core/filelock"
)

func TestNewCLIDeps_Populated(t *testing.T) {
	deps := newCLIDeps()
	assert.Equal(t, version, deps.Version)
	assert.NotNil(t, deps.IsTTY)
	assert.NotNil(t, deps.EnsureDaemon)
	assert.False(t, deps.IsTTY(), "test stdout is not a terminal")
}

func TestNewCLIDeps_EnsureDaemonPropagatesManagerError(t *testing.T) {
	// Passes on windows for the wrong reason: EnsureDaemon fails there
	// because the transport is a unix socket, not because HOME was cleared.
	testutil.RequireUnix(t)

	t.Setenv("HOME", "")
	deps := newCLIDeps()
	assert.Error(t, deps.EnsureDaemon(context.Background()))
}

func TestNewCLIDeps_EnsureDaemonSucceedsWhenLive(t *testing.T) {
	home := testutil.SocketDir(t)
	t.Setenv("HOME", home)
	socket := filepath.Join(home, ".quiver", "quiver.sock")
	require.NoError(t, os.MkdirAll(filepath.Dir(socket), 0o750))
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	assert.NoError(t, newCLIDeps().EnsureDaemon(context.Background()))
}

// /dev/null is a character device but no terminal: a command redirected to
// it must render as piped output, never start the interactive renderer.
func TestFileIsTTY_NonTerminalsAreNot(t *testing.T) {
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = devNull.Close() })

	regular, err := os.CreateTemp(t.TempDir(), "out")
	require.NoError(t, err)
	t.Cleanup(func() { _ = regular.Close() })

	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = reader.Close(); _ = writer.Close() })

	testCases := []struct {
		name string
		file *os.File
	}{
		{name: "null device", file: devNull},
		{name: "regular file", file: regular},
		{name: "pipe", file: writer},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.False(t, fileIsTTY(tc.file))
		})
	}
}

func TestShouldManageDaemon(t *testing.T) {
	testCases := []struct {
		name string
		args []string
		want bool
	}{
		{"no args", nil, true},
		{"regular command", []string{"list"}, true},
		{"daemon run", []string{"daemon"}, false},
		{"daemon with flag", []string{"daemon", "--host", "tcp://:1"}, false},
		{"self-update", []string{"self-update", "--detached", "/tmp/q"}, false},
		{"flags before command", []string{"-o", "json", "ps"}, true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, shouldManageDaemon(tc.args))
		})
	}
}

// sleepProcess spawns a short-lived child whose PID can be signalled safely.
func sleepProcess(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("sleep", "30")
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	return cmd.Process.Pid
}

func isAlive(
	t *testing.T,
	pid int,
) bool {
	t.Helper()
	process, err := os.FindProcess(pid)
	require.NoError(t, err)
	return runtime.GOOS == "windows" || process.Signal(syscall.Signal(0)) == nil
}

func newTestManager(
	t *testing.T,
) *daemon.Manager {
	t.Helper()
	dir := testutil.SocketDir(t)
	return &daemon.Manager{
		Socket:      filepath.Join(dir, "quiver.sock"),
		Home:        dir,
		PIDFile:     filepath.Join(dir, "quiver.pid"),
		HomeLock:    filepath.Join(dir, "core.lock"),
		BootTimeout: time.Second,
	}
}

func TestStopIdleDaemon_NoPIDFileIsNoop(
	t *testing.T,
) {
	mgr := newTestManager(t)
	require.NoError(t, stopIdleDaemon(context.Background(), mgr))
}

func TestStopIdleDaemon_NothingRuns_RemovesTheLeftOver(
	t *testing.T,
) {
	mgr := newTestManager(t)
	stranger := sleepProcess(t)
	require.NoError(t, mgr.RecordPID(stranger))

	require.NoError(t, stopIdleDaemon(t.Context(), mgr))

	assert.False(t, mgr.HasStarted())
	assert.True(t, isAlive(t, stranger))
}

func TestStopIdleDaemon_CoreDoesNotAnswer_SaysSo(
	t *testing.T,
) {
	mgr := startedManager(t)

	require.ErrorIs(t, stopIdleDaemon(t.Context(), mgr), daemon.ErrNotAnswering)

	assert.True(t, mgr.HasStarted())
}

func TestStopIdleDaemon_ProbeFailureKeepsDaemon(
	t *testing.T,
) {
	mgr := newTestManager(t)
	pid := sleepProcess(t)
	require.NoError(t, os.WriteFile(mgr.PIDFile, []byte(strconv.Itoa(pid)), 0o600))

	listener, err := net.Listen("unix", mgr.Socket)
	require.NoError(t, err)
	srv := &http.Server{
		ReadHeaderTimeout: time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}),
	}
	go func() { _ = srv.Serve(listener) }()
	t.Cleanup(func() { _ = srv.Close() })

	require.NoError(t, stopIdleDaemon(context.Background(), mgr))

	_, statErr := os.Stat(mgr.PIDFile)
	assert.NoError(t, statErr, "unprobeable daemon must be left alone")
}

func startedManager(
	t *testing.T,
) *daemon.Manager {
	t.Helper()
	mgr := newTestManager(t)
	held, err := filelock.TryHold(mgr.HomeLock)
	require.NoError(t, err)
	t.Cleanup(func() { _ = held.Close() })
	require.NoError(t, mgr.RecordPID(os.Getpid()))
	return mgr
}

func serveDaemon(
	t *testing.T,
	socket string,
	answers map[string]string,
) {
	t.Helper()
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	srv := &http.Server{
		ReadHeaderTimeout: time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"success":true,"data":` + answers[r.URL.Path] + `}`))
		}),
	}
	go func() { _ = srv.Serve(listener) }()
	t.Cleanup(func() { _ = srv.Close() })
}

func TestStopIdleDaemon_OnlyWhenNothingGoesOn(
	t *testing.T,
) {
	idle := `[{"namespace":"github.com/u/r","state":"ready"}]`
	empty := `{"paused":false,"jobs":[]}`
	testCases := []struct {
		name      string
		runtimes  string
		downloads string
		stopped   bool
	}{
		{"nothing", idle, empty, true},
		{"an arrow runs", `[{"namespace":"github.com/u/r","state":"running"}]`, empty, false},
		{"an update settles", `[{"namespace":"github.com/u/r","state":"outdated","settling":true}]`, empty, false},
		{"a job waits", idle, `{"paused":false,"jobs":[{"id":"a","stage":"queued"}]}`, false},
		{"a job downloads", idle, `{"paused":false,"jobs":[{"id":"a","stage":"downloading"}]}`, false},
		{"the queue is paused", idle, `{"paused":true,"jobs":[{"id":"a","stage":"downloading"}]}`, true},
		{"a job installs while the queue is paused", idle, `{"paused":true,"jobs":[{"id":"a","stage":"installing"}]}`, false},
		{"only finished jobs", idle, `{"paused":false,"jobs":[{"id":"a","stage":"failed"}]}`, true},
		{"the queue cannot be read", idle, `"?"`, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mgr := startedManager(t)
			serveDaemon(t, mgr.Socket, map[string]string{
				"/v0/runtime": tc.runtimes, "/v0/download": tc.downloads, "/v0/system/shutdown": "{}",
			})

			require.NoError(t, stopIdleDaemon(t.Context(), mgr))

			assert.Equal(t, tc.stopped, !mgr.HasStarted())
		})
	}
}

func TestRootCommand_HasCLICommands(t *testing.T) {
	// "daemon" is registered directly by newRootCmd(), outside
	// commands.New(...).Attach(cmd); everything else comes from the command
	// tree wired in internal/cli/commands, whose own wiring test
	// (TestAttach_RegistersEveryTopLevelCommand) is the fuller
	// command-surface check. This just confirms newRootCmd() still attaches
	// both halves.
	root := newRootCmd()

	for _, name := range []string{"daemon", "install", "arrow", "health"} {
		cmd, _, err := root.Find([]string{name})
		require.NoError(t, err, "command %q", name)
		assert.Equal(t, name, cmd.Name())
	}
}

func TestSayTo_WritesALineOfItsOwn(
	t *testing.T,
) {
	tests := map[string]struct {
		lineStart string
		want      string
	}{
		"into a file":            {want: "quiver: Core is still starting: wait\n"},
		"over the spinner's one": {lineStart: clearLine, want: "\r\033[Kquiver: Core is still starting: wait\n"},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			printed := &bytes.Buffer{}

			sayTo(printed, tc.lineStart)("Core is still starting: wait")

			assert.Equal(t, tc.want, printed.String())
		})
	}
}

func TestLineStartOf_NoTerminal_ClearsNothing(
	t *testing.T,
) {
	file, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })

	assert.Empty(t, lineStartOf(file))
}
