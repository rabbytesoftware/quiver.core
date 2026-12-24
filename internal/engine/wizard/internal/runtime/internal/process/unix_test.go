//go:build darwin || linux

package process

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

func leavesOneThatWaits(
	t *testing.T,
) (*models.Config, *os.File) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "wait")
	require.NoError(t, syscall.Mkfifo(path, 0o600))
	config := shell("read line < '" + path + "' & exit 7")
	door, err := os.OpenFile(path, os.O_RDWR, 0o600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = door.Close() })
	return config, door
}

func TestWait_FirstOneLeavesAnother_IsOverWhenBothHaveEnded(
	t *testing.T,
) {
	config, door := leavesOneThatWaits(t)
	proc, err := start(t.Context(), config)
	require.NoError(t, err)

	var after []domainRuntime.Process
	require.NoError(t, proc.Wait(t.Context(), func(
		process domainRuntime.Process,
	) {
		after = append(after, process)
		assert.Equal(t, stillGoing, proc.ExitCode())
		_, err := io.WriteString(door, "go\n")
		require.NoError(t, err)
	}))

	assert.Equal(t, 7, proc.ExitCode())
	require.Len(t, after, 1)
	assert.Equal(t, proc.Started().Group, after[0].Group)
	assert.NotEqual(t, proc.Started().ProcessID, after[0].ProcessID)
}

func TestWait_CancelledWhileOnlyTheOtherOneRuns_EndsIt(
	t *testing.T,
) {
	config, _ := leavesOneThatWaits(t)
	ctx, cancel := context.WithCancel(t.Context())
	proc, err := start(ctx, config)
	require.NoError(t, err)

	var left domainRuntime.Process
	require.ErrorIs(t, proc.Wait(ctx, func(
		process domainRuntime.Process,
	) {
		left = process
		cancel()
	}), context.Canceled)

	<-proc.Done()
	require.True(t, left.IsIdentified())
	assert.False(t, proclist.New().IsRunning(left.ProcessID))
}

func TestAwaitFirst_IsNoChild_SaysSo(
	t *testing.T,
) {
	assert.Error(t, awaitFirst(-2))
}

func TestArgsOf_OnlyAWrappedCommandGoesThroughTheShell(
	t *testing.T,
) {
	config := models.NewConfig([]string{"echo", "one && echo two"})
	assert.Equal(t, []string{"echo", "one && echo two"}, argsOf(config))

	config.ShellWrap = true
	assert.Equal(t, []string{"sh", "-c", "echo one && echo two"}, argsOf(config))
}

func TestAttributesOf_EveryProgramLeadsAGroupOfItsOwn(
	t *testing.T,
) {
	assert.Equal(t, &syscall.SysProcAttr{Setpgid: true}, attributesOf(models.NewConfig(nil)))
}

func TestNew_CannotBeRecognised_EndsWhatItStartedToo(
	t *testing.T,
) {
	printed, out, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = printed.Close() })
	config := shell("(echo here; exec tail -f /dev/null) & wait")
	config.Output = out
	blind := func(
		int,
	) (domainRuntime.ProcessID, error) {
		_, err := printed.Read(make([]byte, 1))
		return domainRuntime.ProcessID{}, errors.Join(os.ErrPermission, err)
	}

	_, err = New(t.Context(), config, domainRuntime.Family{}, blind, open, testGrace)

	require.ErrorIs(t, err, os.ErrPermission)
	require.NoError(t, out.Close())
	_, err = io.Copy(io.Discard, printed)
	assert.NoError(t, err)
}

func TestStart_CannotBeRecognisedAndLeftItsGroup_IsEndedAllTheSame(
	t *testing.T,
) {
	proc := newBaseProcess(t.Context(), models.NewConfig([]string{"sleep", "300"}), open, testGrace)
	proc.cmd.SysProcAttr = nil
	blind := func(
		int,
	) (domainRuntime.ProcessID, error) {
		return domainRuntime.ProcessID{}, os.ErrPermission
	}

	assert.ErrorIs(t, proc.start(t.Context(), blind), os.ErrPermission)
}
