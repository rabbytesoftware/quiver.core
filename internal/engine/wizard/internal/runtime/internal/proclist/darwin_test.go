//go:build darwin

package proclist

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestAppendRunning_WhatHasNoProgram_IsLeftOut(
	t *testing.T,
) {
	tests := map[string]unix.ExternProc{
		"ended, and nobody has asked for its end yet": {P_pid: int32(os.Getpid()), P_stat: zombie},
		"gone since the list was read":                {P_pid: -1},
	}
	for name, proc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Empty(t, appendRunning(nil, &unix.KinfoProc{Proc: proc}))
		})
	}
}

const (
	longRunning = "/bin/sleep"
	asAWaiter   = "QUIVER_PROCLIST_WAITER=1"
)

func startedAs(
	t *testing.T,
	program string,
) int {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), program, "300")
	cmd.Env = append(os.Environ(), asAWaiter)
	_, err := cmd.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	return cmd.Process.Pid
}

func TestList_StartedThroughALink_IsKnownByItsRealPath(
	t *testing.T,
) {
	link := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(longRunning, link))
	pid := startedAs(t, link)
	process, err := darwin{}.Identify(pid)
	require.NoError(t, err)

	assert.Equal(t, longRunning, programOf(pid))
	assert.Equal(t, []string{longRunning}, pathsIn(darwin{}.Describe([]domainRuntime.ProcessID{process})))
}

func pathsIn(
	entries []Entry,
) []string {
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		paths = append(paths, entry.Path)
	}
	return paths
}

func TestProgramOf_Nobody_HasNone(
	t *testing.T,
) {
	assert.Empty(t, programOf(-1))
}

func TestPathOf_ItsFileIsGone_IsWhatItWasStartedWith(
	t *testing.T,
) {
	folder, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	raw, err := os.ReadFile(os.Args[0])
	require.NoError(t, err)
	program := filepath.Join(folder, "program")
	require.NoError(t, os.WriteFile(program, raw, 0o700))
	pid := startedAs(t, program)
	require.NoError(t, os.Remove(program))

	path, err := pathOf(pid)

	require.NoError(t, err)
	assert.Equal(t, program, path)
}
