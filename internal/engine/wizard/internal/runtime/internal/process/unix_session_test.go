//go:build darwin || linux

package process

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

type placement struct {
	session int
	group   int
}

func placementOf(
	t *testing.T,
	pid int,
) placement {
	t.Helper()
	session, err := unix.Getsid(pid)
	require.NoError(t, err)
	group, err := syscall.Getpgid(pid)
	require.NoError(t, err)
	return placement{session: session, group: group}
}

func startWithAnother(
	t *testing.T,
	line string,
) (proc Process, other domainRuntime.ProcessID) {
	t.Helper()
	printed, output, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, printed.Close()) })
	config := shell(line)
	config.Output = output
	proc, err = start(t.Context(), config)
	require.NoError(t, err)
	t.Cleanup(func() { _ = syscall.Kill(-startedOf(proc).PID, syscall.SIGKILL) })
	require.NoError(t, output.Close())

	number, err := bufio.NewReader(printed).ReadString('\n')
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(number))
	require.NoError(t, err)
	other, err = proclist.New().Identify(pid)
	require.NoError(t, err)
	return proc, other
}

func TestUnixProcess_RunsInItsOwnSession(
	t *testing.T,
) {
	proc, other := startWithAnother(t, "sleep 300 & echo $!; wait")
	first := startedOf(proc).PID
	own := placement{session: first, group: first}

	assert.Equal(t, own, placementOf(t, first))
	assert.Equal(t, own, placementOf(t, other.PID))
	assert.NotEqual(t, own.session, placementOf(t, os.Getpid()).session, "it would share the terminal of Core")
}

func TestUnixProcess_Stop_OwnSession_TakesTheGrandchild(
	t *testing.T,
) {
	proc, other := startWithAnother(t, "sleep 300 & echo $!; wait")
	running := open(startedOf(proc))

	require.NoError(t, running.Signal(t.Context(), domainstep.SignalKindGraceful))
	require.NoError(t, running.AwaitEnd(t.Context(), testGrace))

	<-proc.Done()
	assert.False(t, proclist.New().IsRunning(other))
}

func TestUnixProcess_OwnSession_TheOneThatGoesOnIsTakenBackFromItsRow(
	t *testing.T,
) {
	proc, other := startWithAnother(t, "sleep 300 & echo $!")
	first := startedOf(proc)
	var row domainRuntime.Process

	require.NoError(t, proc.Wait(t.Context(), func(
		process domainRuntime.Process,
	) {
		row = process
		again := open(row)
		require.NoError(t, again.Signal(t.Context(), domainstep.SignalKindGraceful))
		require.NoError(t, again.AwaitEnd(t.Context(), testGrace))
	}))

	want := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: other, First: first.ProcessID, Group: first.PID}}
	assert.Equal(t, want, row)
	assert.Empty(t, proc.Left())
	assert.Equal(t, 0, proc.ExitCode())
}
