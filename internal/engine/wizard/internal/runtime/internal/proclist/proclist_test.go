package proclist_test

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

const waitEnv = "QUIVER_PROCLIST_WAITER"

func TestMain(
	m *testing.M,
) {
	if os.Getenv(waitEnv) != "" {
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	os.Exit(m.Run())
}

func startWaiter(
	t *testing.T,
	program string,
) (*exec.Cmd, func()) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), program)
	cmd.Env = append(os.Environ(), waitEnv+"=1")
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	return cmd, func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	}
}

func copyOfThisProgram(
	t *testing.T,
	folder string,
) string {
	t.Helper()
	self, err := os.Executable()
	require.NoError(t, err)
	raw, err := os.ReadFile(self)
	require.NoError(t, err)
	folder, err = filepath.EvalSymlinks(folder)
	require.NoError(t, err)
	path := filepath.Join(folder, filepath.Base(self))
	require.NoError(t, os.WriteFile(path, raw, 0o700))
	return path
}

func pathsOf(
	entries []proclist.Entry,
	pids ...int,
) map[int]string {
	wanted := map[int]string{}
	for _, pid := range pids {
		wanted[pid] = ""
	}
	for _, entry := range entries {
		if _, ok := wanted[entry.PID]; ok {
			wanted[entry.PID] = entry.Path
		}
	}
	return wanted
}

func TestList_SameNameInTwoFolders_AreToldApartByPath(
	t *testing.T,
) {
	list := proclist.New()
	first := copyOfThisProgram(t, t.TempDir())
	second := copyOfThisProgram(t, t.TempDir())
	one, endOne := startWaiter(t, first)
	two, endTwo := startWaiter(t, second)
	defer endOne()
	defer endTwo()

	entries, err := list.List(t.Context())

	require.NoError(t, err)
	assert.Equal(t, map[int]string{one.Process.Pid: first, two.Process.Pid: second},
		pathsOf(entries, one.Process.Pid, two.Process.Pid))
}

func TestStartedAt_RunningThenEnded_IsKnownOnlyWhileItRuns(
	t *testing.T,
) {
	list := proclist.New()
	before := time.Now().Add(-2 * time.Second)
	child, end := startWaiter(t, copyOfThisProgram(t, t.TempDir()))
	pid := child.Process.Pid

	started, err := list.StartedAt(pid)
	require.NoError(t, err)
	assert.WithinRange(t, started, before, time.Now().Add(2*time.Second))

	again, err := list.StartedAt(pid)
	require.NoError(t, err)
	assert.True(t, list.SameStart(started, again))
	assert.False(t, list.SameStart(started, started.Add(time.Hour)))

	mark, err := list.Mark(pid)
	require.NoError(t, err)
	markAgain, err := list.Mark(pid)
	require.NoError(t, err)
	assert.Equal(t, mark, markAgain)

	entries, err := list.List(t.Context())
	require.NoError(t, err)
	assert.Contains(t, entries, proclist.Entry{PID: pid, StartedAt: again, Path: child.Path})

	end()
	_, err = list.StartedAt(pid)
	require.ErrorIs(t, err, proclist.ErrNotRunning)
	_, err = list.Mark(pid)
	require.ErrorIs(t, err, proclist.ErrNotRunning)
}

func TestStartedAt_NoSuchProcess_SaysSo(
	t *testing.T,
) {
	_, err := proclist.New().StartedAt(1 << 30)

	assert.ErrorIs(t, err, proclist.ErrNotRunning)
}
