package proclist_test

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

const (
	waitEnv  = "QUIVER_PROCLIST_WAITER"
	rounding = 2 * time.Second
)

func TestMain(
	m *testing.M,
) {
	if os.Getenv(waitEnv) != "" {
		_, _ = io.Copy(os.Stdout, os.Stdin)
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

func TestIdentify_TheSameProcess_IsAlwaysTheSame(
	t *testing.T,
) {
	list := proclist.New()
	child, end := startWaiter(t, copyOfThisProgram(t, t.TempDir()))

	process, err := list.Identify(child.Process.Pid)
	require.NoError(t, err)
	again, err := list.Identify(child.Process.Pid)
	require.NoError(t, err)

	assert.True(t, process.IsIdentified())
	assert.Equal(t, process, again)
	assert.True(t, list.IsRunning(process))
	assert.False(t, list.IsRunning(domainRuntime.ProcessID{PID: process.PID, Birth: "another"}))
	assert.False(t, list.IsRunning(domainRuntime.ProcessID{PID: process.PID}))

	entries, err := list.List(t.Context())
	require.NoError(t, err)
	at := slices.IndexFunc(entries, func(
		entry proclist.Entry,
	) bool {
		return entry.ProcessID == process
	})
	require.GreaterOrEqual(t, at, 0)
	assert.Equal(t, child.Path, entries[at].Path)
	assert.False(t, entries[at].StartedAt.IsZero())

	end()
	assert.False(t, list.IsRunning(process))
	late, err := list.Identify(process.PID)
	isStillHeld := err == nil && late == process
	assert.True(t, isStillHeld || errors.Is(err, proclist.ErrNotRunning), "whoever has an ended program open on Windows keeps its number")
}

func TestIdentify_StartedLater_IsAnotherEvenWithTheSameProgram(
	t *testing.T,
) {
	list := proclist.New()
	program := copyOfThisProgram(t, t.TempDir())
	one, endOne := startWaiter(t, program)
	two, endTwo := startWaiter(t, program)
	defer endOne()
	defer endTwo()

	first, err := list.Identify(one.Process.Pid)
	require.NoError(t, err)
	second, err := list.Identify(two.Process.Pid)
	require.NoError(t, err)

	assert.NotEqual(t, first, second)
}

func TestIdentify_NoSuchProcess_SaysSo(
	t *testing.T,
) {
	for _, pid := range []int{-1, 0, 1 << 30} {
		_, err := proclist.New().Identify(pid)

		assert.ErrorIs(t, err, proclist.ErrNotRunning)
		assert.False(t, proclist.New().IsRunning(domainRuntime.ProcessID{PID: pid, Birth: "1"}))
	}
}

func TestBeganAt_IsTheTimeOfTheClock(
	t *testing.T,
) {
	before := time.Now()
	child, end := startWaiter(t, copyOfThisProgram(t, t.TempDir()))

	began, err := proclist.New().BeganAt(child.Process.Pid)
	require.NoError(t, err)
	assert.WithinRange(t, began, before.Add(-rounding), time.Now().Add(rounding))
	since, err := proclist.New().TakenSince(child.Process.Pid)
	require.NoError(t, err)
	assert.False(t, since.After(began))

	end()
	gone, err := proclist.New().BeganAt(child.Process.Pid)
	require.ErrorIs(t, err, proclist.ErrNotRunning)
	assert.True(t, gone.IsZero())
}
