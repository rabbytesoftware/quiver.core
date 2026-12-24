//go:build windows

package process

import (
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

func leashed(
	t *testing.T,
	cmd *exec.Cmd,
) *leash {
	t.Helper()
	cmd.SysProcAttr = &syscall.SysProcAttr{}
	held, err := newLeash(cmd, &models.Config{})
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	found, err := proclist.New().Identify(cmd.Process.Pid)
	require.NoError(t, err)
	require.NoError(t, held.hold(domainRuntime.Process{Family: domainRuntime.Family{ProcessID: found}}))
	return held
}

func TestLeash_LetRun_RunsAndOutlivesIt(
	t *testing.T,
) {
	cmd := exec.CommandContext(t.Context(), "cmd.exe", "/C", "set /p held= & exit 3")
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	held := leashed(t, cmd)

	require.NoError(t, held.letRun(cmd.Process.Pid))
	held.release()
	require.NoError(t, stdin.Close())

	require.Error(t, cmd.Wait())
	assert.Equal(t, 3, cmd.ProcessState.ExitCode())
}

func TestLeash_Released_EndsWithoutRunning(
	t *testing.T,
) {
	mark := filepath.Join(t.TempDir(), "mark")
	cmd := exec.CommandContext(t.Context(), "cmd.exe", "/C", "echo ran > "+mark)

	leashed(t, cmd).release()

	_ = cmd.Wait()
	assert.NoFileExists(t, mark)
}

func TestLeash_ItIsGoneAlready_IsNoFailure(
	t *testing.T,
) {
	cmd := exec.CommandContext(t.Context(), "cmd.exe", "/C", "exit 0")
	held := leashed(t, cmd)
	defer held.release()
	require.NoError(t, cmd.Process.Kill())
	require.NoError(t, awaitFirst(cmd.Process.Pid))

	assert.NoError(t, held.letRun(cmd.Process.Pid))
	require.Error(t, cmd.Wait())
}
