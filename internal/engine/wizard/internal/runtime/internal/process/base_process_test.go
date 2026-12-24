package process

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/browser"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

func start(
	ctx context.Context,
	config *models.Config,
) (Process, error) {
	return New(ctx, config, domainRuntime.Family{}, proclist.New().Identify, open)
}

func open(
	process domainRuntime.Process,
) program.Program {
	return program.New(proclist.New(), browser.New(), ticked, process)
}

func ticked(
	time.Duration,
) (<-chan time.Time, func()) {
	ticks := make(chan time.Time)
	close(ticks)
	return ticks, func() {}
}

func unmoved(
	t *testing.T,
) func(
	process domainRuntime.Process,
) {
	t.Helper()
	return func(process domainRuntime.Process) { t.Errorf("the program went on as %d", process.PID) }
}

func printedBy(
	t *testing.T,
	config *models.Config,
) (string, int) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "printed.log")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	config.Output = file

	proc, err := start(t.Context(), config)
	require.NoError(t, err)
	require.NoError(t, file.Close())
	require.NoError(t, proc.Wait(t.Context(), unmoved(t)))

	printed, err := os.ReadFile(path)
	require.NoError(t, err)
	return strings.ReplaceAll(string(printed), "\r\n", "\n"), proc.ExitCode()
}

func shell(
	command string,
) *models.Config {
	config := models.NewConfig([]string{command})
	config.ShellWrap = true
	return config
}

func TestOutput_BothStreams_LandInTheFile(
	t *testing.T,
) {
	printed, exit := printedBy(t, shell("(echo out) && (echo err)>&2 && exit 3"))

	assert.Equal(t, "out\nerr\n", printed)
	assert.Equal(t, 3, exit)
}

func TestOutput_ParentClosesItsHandle_ProgramKeepsWriting(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "printed.log")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	said, say, err := os.Pipe()
	require.NoError(t, err)
	config := models.NewConfig([]string{os.Args[0], "-test.run=^TestEcho$"})
	config.Output = file
	config.Env[echoEnv] = "1"
	proc := newBaseProcess(t.Context(), config, open)
	proc.cmd.Stdin = said
	require.NoError(t, proc.start(t.Context(), proclist.New().Identify))

	require.NoError(t, file.Close())
	require.NoError(t, said.Close())
	_, err = io.WriteString(say, "after the handle was closed")
	require.NoError(t, err)
	require.NoError(t, say.Close())
	require.NoError(t, proc.Wait(context.Background(), unmoved(t)))

	printed, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(printed), "after the handle was closed")
}

func TestOutput_NoFile_RunsAllTheSame(
	t *testing.T,
) {
	proc, err := start(t.Context(), shell("echo dropped"))
	require.NoError(t, err)

	require.NoError(t, proc.Wait(t.Context(), unmoved(t)))

	assert.Equal(t, 0, proc.ExitCode())
}

const echoEnv = "QUIVER_PROCESS_ECHO"

func TestEcho(
	t *testing.T,
) {
	if os.Getenv(echoEnv) == "" {
		t.Skip("runs only as the child of TestOutput_ParentClosesItsHandle_ProgramKeepsWriting")
	}
	_, err := io.Copy(os.Stdout, os.Stdin)
	require.NoError(t, err)
}

func longRunning() *models.Config {
	if runtime.GOOS == "windows" {
		return shell("ping -n 300 127.0.0.1 > nul")
	}
	return shell("sleep 300")
}

func TestIdentity_IsTheProcessThatWasStarted(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	proc, err := start(ctx, longRunning())
	require.NoError(t, err)

	assert.Equal(t, stillGoing, proc.ExitCode())
	assert.True(t, proclist.New().IsRunning(proc.Started().ProcessID))

	cancel()
	<-proc.Done()
	assert.False(t, proclist.New().IsRunning(proc.Started().ProcessID))
}

func TestWait_CancelledContextReturnsOnlyOnceTheProcessIsGone(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	proc, err := start(ctx, longRunning())
	require.NoError(t, err)

	cancel()
	require.ErrorIs(t, proc.Wait(ctx, unmoved(t)), context.Canceled)

	assert.False(t, proclist.New().IsRunning(proc.Started().ProcessID))
}

func TestNew_WhatCannotStart_SaysSo(
	t *testing.T,
) {
	_, err := start(t.Context(), &models.Config{})
	require.ErrorIs(t, err, models.ErrEmptyCommand)

	_, err = start(t.Context(), models.NewConfig([]string{filepath.Join(t.TempDir(), "missing")}))
	assert.ErrorContains(t, err, "process: start")
}

func TestNew_CannotBeRecognised_DoesNotStayRunning(
	t *testing.T,
) {
	list := proclist.New()
	var started domainRuntime.ProcessID
	blind := func(
		pid int,
	) (domainRuntime.ProcessID, error) {
		started, _ = list.Identify(pid)
		return domainRuntime.ProcessID{}, os.ErrPermission
	}

	_, err := New(t.Context(), longRunning(), domainRuntime.Family{}, blind, open)

	require.ErrorIs(t, err, os.ErrPermission)
	require.True(t, started.IsIdentified())
	assert.False(t, list.IsRunning(started))
}

func leavesOneThatPrints() *models.Config {
	if runtime.GOOS == "windows" {
		return shell("ping -t 127.0.0.1")
	}
	return shell("(echo here; exec tail -f /dev/null) & wait")
}

func TestNew_CannotBeRecognised_EndsWhatItStartedToo(
	t *testing.T,
) {
	printed, out, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = printed.Close() })
	config := leavesOneThatPrints()
	config.Output = out
	blind := func(
		int,
	) (domainRuntime.ProcessID, error) {
		_, err := printed.Read(make([]byte, 1))
		return domainRuntime.ProcessID{}, errors.Join(os.ErrPermission, err)
	}

	_, err = New(t.Context(), config, domainRuntime.Family{}, blind, open)

	require.ErrorIs(t, err, os.ErrPermission)
	require.NoError(t, out.Close())
	_, err = io.Copy(io.Discard, printed)
	assert.NoError(t, err)
}

func TestNew_CancelledWhileItCannotBeRecognised_Returns(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	asked := make(chan struct{})
	proc := newBaseProcess(ctx, longRunning(), open)
	kill := proc.cmd.Cancel
	proc.cmd.Cancel = func() error {
		close(asked)
		return kill()
	}
	blind := func(
		int,
	) (domainRuntime.ProcessID, error) {
		cancel()
		<-asked
		return domainRuntime.ProcessID{}, os.ErrPermission
	}

	assert.ErrorIs(t, proc.start(ctx, blind), os.ErrPermission)
}

func TestWait_ItsEndIsSeenBeforeItsTime_SaysWhetherWeEndedIt(
	t *testing.T,
) {
	tests := map[string]struct {
		cause    error
		isKilled bool
		want     error
	}{
		"nobody ended it":                {nil, false, nil},
		"Core ends and killed it":        {shutdown.ErrEnding, true, context.Canceled},
		"Core ends and it went on":       {shutdown.ErrEnding, false, nil},
		"a person cancelled":             {context.Canceled, true, context.Canceled},
		"a person cancelled as it ended": {context.Canceled, false, context.Canceled},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			over := make(chan struct{})
			close(over)
			ended := &baseProcess{done: over}
			ended.isKilled.Store(tc.isKilled)
			if tc.cause != nil {
				cancel(tc.cause)
			}

			assert.Equal(t, tc.want, ended.Wait(quietlyOver{Context: ctx}, unmoved(t)))
		})
	}
}

func TestLeft_ItCannotBeKilled_NamesIt(
	t *testing.T,
) {
	started := domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: 7, Birth: "born"}}}
	stubborn := &baseProcess{open: openUndying, current: started, done: make(chan struct{})}

	assert.Equal(t, []domainRuntime.ProcessID{started.ProcessID}, stubborn.Left())
}

func TestNoteKilled_CoreEnds_LeavesAloneOnlyWhatOutlivedTheFirst(
	t *testing.T,
) {
	tests := map[string]struct {
		before func(
			process *baseProcess,
		)
		want bool
	}{
		"the first one runs":    {func(*baseProcess) {}, true},
		"the first one is over": {(*baseProcess).noteFirstOver, false},
	}
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(shutdown.ErrEnding)

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			process := &baseProcess{patience: time.Minute}
			tc.before(process)

			process.noteKilled(ctx)

			assert.Equal(t, tc.want, process.isKilled.Load())
		})
	}
}

func TestKill_CannotBeSignalled_SaysSo(
	t *testing.T,
) {
	known := make(chan struct{})
	close(known)
	refusing := &baseProcess{known: known, open: func(
		domainRuntime.Process,
	) program.Program {
		return refused{}
	}}

	assert.ErrorIs(t, refusing.kill(t.Context()), os.ErrPermission)
}

type refused struct {
	program.Program
}

func (refused) Signal(
	context.Context,
	domainstep.SignalKind,
) error {
	return os.ErrPermission
}

func TestEnvMapToSlice_NamesEveryVariable(
	t *testing.T,
) {
	assert.ElementsMatch(t, []string{"A=1", "B=two words"}, envMapToSlice(map[string]string{"A": "1", "B": "two words"}))
	assert.Empty(t, envMapToSlice(nil))
}
