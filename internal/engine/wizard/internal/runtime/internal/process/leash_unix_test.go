//go:build darwin || linux

package process

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func leashed(
	t *testing.T,
	cmd *exec.Cmd,
) *leash {
	t.Helper()
	held, err := newLeash(cmd)
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	held.listened()
	return held
}

func TestLeash_LetRun_RunsTheCommandItself(
	t *testing.T,
) {
	folder := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(folder, "run.sh"), []byte("#!/bin/sh\nexit 3\n"), 0o700))
	cmd := exec.CommandContext(t.Context(), "./run.sh")
	cmd.Dir = folder
	held := leashed(t, cmd)
	defer held.release()

	require.NoError(t, held.letRun(cmd.Process.Pid))

	require.Error(t, cmd.Wait())
	assert.Equal(t, 3, cmd.ProcessState.ExitCode())
}

func TestLeash_Released_EndsWithoutRunning(
	t *testing.T,
) {
	mark := filepath.Join(t.TempDir(), "mark")
	cmd := exec.CommandContext(t.Context(), "touch", mark)

	leashed(t, cmd).release()

	require.Error(t, cmd.Wait())
	assert.NoFileExists(t, mark)
}

func TestLeash_ItIsGoneAlready_IsNoFailure(
	t *testing.T,
) {
	cmd := exec.CommandContext(t.Context(), "true")
	held := leashed(t, cmd)
	defer held.release()
	require.NoError(t, cmd.Process.Kill())
	require.Error(t, cmd.Wait())

	assert.NoError(t, held.letRun(cmd.Process.Pid))
}

func TestNewLeash_NoSuchProgram_SaysSo(
	t *testing.T,
) {
	_, err := newLeash(exec.CommandContext(t.Context(), "./missing"))

	assert.ErrorIs(t, err, os.ErrNotExist)
}
