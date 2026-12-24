package runtime

import (
	"context"
	stdruntime "runtime"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func newRuntime(
	t *testing.T,
) Runtime {
	t.Helper()
	rt, err := New(NewTicker)
	require.NoError(t, err)
	return rt
}

func startWaiting(
	t *testing.T,
	rt Runtime,
) Process {
	t.Helper()
	command := "sleep 300"
	if stdruntime.GOOS == "windows" {
		command = "ping -n 300 127.0.0.1"
	}
	config := NewConfig([]string{command})
	config.ShellWrap = true
	proc, err := rt.Start(t.Context(), config)
	require.NoError(t, err)
	return proc
}

func TestNewForOS_OnlyWhatQuiverRunsOn(
	t *testing.T,
) {
	for os, want := range map[string]error{
		"darwin": nil, "linux": nil, "windows": nil, "freebsd": ErrUnsupportedOS, "": ErrUnsupportedOS,
	} {
		_, err := newForOS(os, NewTicker)

		assert.ErrorIs(t, err, want, os)
	}
}

func TestStart_RunsTheCommand(
	t *testing.T,
) {
	config := NewConfig([]string{"echo hello && exit 3"})
	config.ShellWrap = true

	proc, err := newRuntime(t).Start(t.Context(), config)

	require.NoError(t, err)
	require.NoError(t, proc.Wait(t.Context()))
	assert.Equal(t, 3, proc.ExitCode())

	_, err = newRuntime(t).Start(t.Context(), NewConfig(nil))
	assert.ErrorIs(t, err, ErrEmptyCommand)
}

func TestRuntime_KnowsTheProcessItStarted(
	t *testing.T,
) {
	rt := newRuntime(t)
	proc := startWaiting(t, rt)
	process := proc.Identity()

	running, err := rt.Running(t.Context())

	require.NoError(t, err)
	assert.True(t, slices.ContainsFunc(running, func(
		entry Entry,
	) bool {
		return entry.ProcessID == process
	}))
	assert.True(t, rt.IsRunning(process))
	assert.True(t, rt.IsTaken(process.PID))
	assert.False(t, rt.IsTaken(0))
	assert.False(t, rt.IsRunning(domainRuntime.ProcessID{PID: process.PID}))

	require.NoError(t, rt.End(t.Context(), domainRuntime.Process{ProcessID: process}, time.Minute))
	<-proc.Done()
	assert.False(t, rt.IsRunning(process))
	assert.Nil(t, rt.Program(domainRuntime.Process{ProcessID: process}).Left())
	assert.NoError(t, rt.End(t.Context(), domainRuntime.Process{ProcessID: process}, time.Minute))
}

func TestEnd_ShutdownIsUnderWay_EndsItAllTheSame(
	t *testing.T,
) {
	rt := newRuntime(t)
	proc := startWaiting(t, rt)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.NoError(t, rt.End(ctx, domainRuntime.Process{ProcessID: proc.Identity()}, time.Minute))

	<-proc.Done()
}

func TestSignalled_UnknownKind_SaysSo(
	t *testing.T,
) {
	rt := newRuntime(t)
	proc := startWaiting(t, rt)
	program := rt.Program(domainRuntime.Process{ProcessID: proc.Identity()})

	require.ErrorIs(t, signalled(t.Context(), program, "bogus", time.Minute), ErrInvalidSignal)

	require.NoError(t, signalled(t.Context(), program, domainstep.SignalKindKill, time.Minute))
}
