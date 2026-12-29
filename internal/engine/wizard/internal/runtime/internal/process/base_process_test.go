package process

import (
	"context"
	"io"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/process/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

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
		t.Skip("runs only as the child of another test")
	}
	_, err := io.Copy(os.Stdout, os.Stdin)
	require.NoError(t, err)
}

func TestIdentity_IsTheProcessThatWasStarted(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	proc, err := start(ctx, longRunning())
	require.NoError(t, err)

	assert.Equal(t, stillGoing, proc.ExitCode())
	assert.True(t, proclist.New().IsRunning(startedOf(proc).ProcessID))

	cancel()
	<-proc.Done()
	assert.False(t, proclist.New().IsRunning(startedOf(proc).ProcessID))
}

func TestWait_CancelledContextReturnsOnlyOnceTheProcessIsGone(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	proc, err := start(ctx, longRunning())
	require.NoError(t, err)

	cancel()
	require.ErrorIs(t, proc.Wait(ctx, unmoved(t)), context.Canceled)

	assert.False(t, proclist.New().IsRunning(startedOf(proc).ProcessID))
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

	_, err := New(t.Context(), longRunning(), blind, open, testGrace)

	require.ErrorIs(t, err, os.ErrPermission)
	require.True(t, started.IsIdentified())
	assert.False(t, list.IsRunning(started))
}

func startsAnother() *models.Config {
	if goruntime.GOOS == "windows" {
		return shell("ping -n 300 127.0.0.1 > nul")
	}
	return shell("sleep 300 & sleep 300")
}

func TestNew_ItsNumberCannotBeSaved_EndsWithAllItStarted(
	t *testing.T,
) {
	var started domainRuntime.Process
	config := startsAnother()
	config.Record = func(
		process domainRuntime.Process,
	) error {
		started = process
		return os.ErrClosed
	}

	_, err := start(t.Context(), config)

	require.ErrorIs(t, err, os.ErrClosed)
	assert.NotContains(t, err.Error(), "process: end")
	require.True(t, started.IsIdentified())
	left := open(started)
	left.Look()
	assert.Nil(t, left.Left())
}

func endingTheRun(
	cancel context.CancelCauseFunc,
	err error,
) func(
	process domainRuntime.Process,
) error {
	return func(
		domainRuntime.Process,
	) error {
		cancel(shutdown.ErrEnding)
		return err
	}
}

func TestNew_TheRunEndsWhileItsNumberIsSaved_TheProgramEndsToo(
	t *testing.T,
) {
	ctx, cancel := context.WithCancelCause(t.Context())
	config := longRunning()
	config.Record = endingTheRun(cancel, nil)

	proc, err := start(ctx, config)

	require.NoError(t, err)
	require.ErrorIs(t, proc.Wait(ctx, tellNobody), context.Canceled)
	assert.False(t, proclist.New().IsRunning(startedOf(proc).ProcessID))
}

func TestNew_ItsTimeBeginsOnceItsNumberIsSaved(
	t *testing.T,
) {
	var order []string
	config := shell("exit 0")
	config.Record = func(
		domainRuntime.Process,
	) error {
		order = append(order, "saved")
		return nil
	}
	config.Within = func(
		ctx context.Context,
	) context.Context {
		order = append(order, "begun")
		return ctx
	}

	proc, err := start(t.Context(), config)

	require.NoError(t, err)
	assert.Equal(t, []string{"saved", "begun"}, order)
	assert.NoError(t, proc.Wait(t.Context(), tellNobody))
}

func overAlready() *baseProcess {
	over := make(chan struct{})
	close(over)
	return &baseProcess{done: over, grace: testGrace}
}

func TestWait_ItsEndIsSeenBeforeItsTime_SaysWhetherWeEndedIt(
	t *testing.T,
) {
	tests := map[string]struct {
		cause    error
		isKilled bool
		want     error
	}{
		"Core ends and killed it":        {shutdown.ErrEnding, true, context.Canceled},
		"Core ends and it went on":       {shutdown.ErrEnding, false, nil},
		"a person cancelled":             {context.Canceled, true, context.Canceled},
		"a person cancelled as it ended": {context.Canceled, false, context.Canceled},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			ended := overAlready()
			ended.isKilled.Store(tc.isKilled)

			assert.Equal(t, tc.want, ended.Wait(endingWith(t, tc.cause), unmoved(t)))
		})
	}
}

func TestWait_NobodyEndedIt_IsNoFailure(
	t *testing.T,
) {
	assert.NoError(t, overAlready().Wait(t.Context(), unmoved(t)))
}

func TestNew_TheRunIsOverAlready_StartsNobody(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	mark := filepath.Join(t.TempDir(), "mark")

	_, err := start(ctx, shell("echo ran > "+mark))

	require.ErrorIs(t, err, context.Canceled)
	assert.NoFileExists(t, mark)
}

func openUndying(
	process domainRuntime.Process,
) program.Program {
	return mocks.Undying{Program: open(process), Process: process.ProcessID}
}

func TestWait_OneCannotBeKilled_IsWaitedForNoLonger(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	proc := newBaseProcess(ctx, longRunning(), openUndying, testGrace)
	told := make(chan struct{})
	t.Cleanup(func() { close(told) })
	proc.awaitFirst = func(
		int,
	) error {
		<-told
		return nil
	}
	require.NoError(t, proc.start(ctx, proclist.New().Identify))

	cancel()
	require.ErrorIs(t, proc.Wait(ctx, unmoved(t)), context.Canceled)

	<-proc.Done()
	assert.Equal(t, stillGoing, proc.ExitCode())
}

func (stays) Signal(
	context.Context,
	domainstep.SignalKind,
) error {
	return nil
}

func (stays) AwaitEnd(
	context.Context,
	time.Duration,
) error {
	return program.ErrStillRunning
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
